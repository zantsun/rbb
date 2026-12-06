// Package rcon implements a client for Rust's WebSocket RCON ("WebRCON"). Once
// connected, the Rust server broadcasts every console line to all RCON clients
// as a JSON frame; the client reads those frames and hands each to a callback.
// Connection drops recover with exponential backoff.
//
// The client supports both read queries (serverinfo, playerlist) via Query and
// admin write commands (ban, mute, kick, say, ...) via Command. Both share the
// same send-and-wait machinery: each outgoing frame carries a unique Identifier
// (>= commandIdentifierBase) and its response is delivered through a pending
// channel keyed by that Identifier. A keepalive goroutine issues a cheap
// serverinfo query so a quiet server still produces traffic.
package rcon

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
)

// Options configures the client's endpoint and timing.
type Options struct {
	Address           string
	Password          string
	TLS               bool
	ReconnectDelay    time.Duration
	MaxReconnectDelay time.Duration
	WriteTimeout      time.Duration
	PongTimeout       time.Duration
	PingInterval      time.Duration
}

func (o Options) url() string {
	scheme := "ws"
	if o.TLS {
		scheme = "wss"
	}
	return fmt.Sprintf("%s://%s/%s", scheme, o.Address, o.Password)
}

// Message is a single frame as emitted by the Rust WebRCON endpoint.
type Message struct {
	Message    string `json:"Message"`
	Identifier int    `json:"Identifier"`
	Type       string `json:"Type"`
	Stacktrace string `json:"Stacktrace"`
}

// Client maintains a resilient connection to a Rust RCON endpoint.
type Client struct {
	opts      Options
	logger    *slog.Logger
	connected atomic.Bool

	connMu  sync.Mutex
	conn    *websocket.Conn
	writeMu sync.Mutex

	nextID    atomic.Int32
	pendingMu sync.Mutex
	pending   map[int]chan Message
}

// New builds a client. It does not connect; call Run.
func New(opts Options, logger *slog.Logger) *Client {
	if logger == nil {
		logger = slog.Default()
	}
	c := &Client{
		opts:    opts,
		logger:  logger,
		pending: make(map[int]chan Message),
	}
	c.nextID.Store(commandIdentifierBase)
	return c
}

// Connected reports whether the client currently holds a live connection.
func (c *Client) Connected() bool { return c.connected.Load() }

// Query sends a read-only console command over the live connection and returns
// its response. It fails fast when not connected. Only read queries such as
// "serverinfo" and "playerlist" are intended here.
func (c *Client) Query(ctx context.Context, name string) (string, error) {
	return c.sendAndWait(ctx, name)
}

// Command sends an arbitrary admin command (ban, mute, kick, say, ...) over the
// live connection and returns the server's response. It fails fast when not
// connected.
func (c *Client) Command(ctx context.Context, cmd string) (string, error) {
	return c.sendAndWait(ctx, cmd)
}

// sendAndWait writes a single command frame with a unique Identifier and waits
// for the matching response (or ctx cancellation). Shared by Query and Command.
func (c *Client) sendAndWait(ctx context.Context, message string) (string, error) {
	conn := c.currentConn()
	if conn == nil {
		return "", errors.New("rcon is not connected")
	}

	id := int(c.nextID.Add(1))
	ch := make(chan Message, 1)
	c.pendingMu.Lock()
	c.pending[id] = ch
	c.pendingMu.Unlock()
	defer c.dropPending(id)

	if err := c.writeJSON(conn, command{Identifier: id, Message: message, Name: "rust-big-brother"}); err != nil {
		return "", fmt.Errorf("send command %q: %w", message, err)
	}

	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case msg := <-ch:
		if msg.Stacktrace != "" {
			return msg.Message, fmt.Errorf("command %q failed: %s", message, msg.Stacktrace)
		}
		return msg.Message, nil
	}
}

// Run connects and invokes onMessage for every console frame received,
// reconnecting with exponential backoff until ctx is cancelled.
func (c *Client) Run(ctx context.Context, onMessage func(Message)) {
	delay := c.opts.ReconnectDelay

	for {
		if ctx.Err() != nil {
			return
		}

		connected, err := c.connectAndRead(ctx, onMessage)
		c.connected.Store(false)
		c.failPending("rcon connection lost")

		if ctx.Err() != nil {
			return
		}

		if connected {
			delay = c.opts.ReconnectDelay
		}
		if err != nil {
			c.logger.Warn("rcon connection lost, reconnecting",
				slog.String("error", err.Error()),
				slog.String("retry_in", delay.String()),
			)
		}

		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}

		delay *= 2
		if delay > c.opts.MaxReconnectDelay {
			delay = c.opts.MaxReconnectDelay
		}
	}
}

func (c *Client) connectAndRead(ctx context.Context, onMessage func(Message)) (bool, error) {
	dialer := websocket.Dialer{HandshakeTimeout: 15 * time.Second}

	conn, _, err := dialer.DialContext(ctx, c.opts.url(), http.Header{})
	if err != nil {
		return false, fmt.Errorf("dial rcon: %w", err)
	}
	defer conn.Close()

	c.setConn(conn)
	defer c.setConn(nil)

	c.connected.Store(true)
	c.logger.Info("rcon connected", slog.String("address", c.opts.Address))

	// Keepalive: Rust WebRCON does not reliably answer WebSocket pings, so the
	// read deadline is reset on every frame, and a goroutine periodically issues
	// a cheap "serverinfo" query so a quiet server still produces traffic.
	conn.SetReadDeadline(time.Now().Add(c.opts.PongTimeout))

	readCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	go c.keepalive(readCtx, conn)
	// Unblock ReadJSON as soon as the caller cancels (server switch, shutdown);
	// otherwise the socket lingers until the read deadline (PongTimeout).
	go func() {
		<-readCtx.Done()
		conn.Close()
	}()

	for {
		var msg Message
		if err := conn.ReadJSON(&msg); err != nil {
			if ctx.Err() != nil {
				return true, nil
			}
			if websocket.IsCloseError(err, websocket.CloseNormalClosure, websocket.CloseGoingAway) {
				return true, errors.New("server closed the connection")
			}
			return true, fmt.Errorf("read rcon message: %w", err)
		}

		conn.SetReadDeadline(time.Now().Add(c.opts.PongTimeout))

		if msg.Identifier == keepaliveIdentifier {
			continue
		}
		if c.deliverPending(msg) {
			continue
		}
		if msg.Message != "" {
			onMessage(msg)
		}
	}
}

const keepaliveIdentifier = 1000
const commandIdentifierBase = 1001

type command struct {
	Identifier int    `json:"Identifier"`
	Message    string `json:"Message"`
	Name       string `json:"Name"`
}

func (c *Client) keepalive(ctx context.Context, conn *websocket.Conn) {
	ticker := time.NewTicker(c.opts.PingInterval)
	defer ticker.Stop()

	keepalive := command{Identifier: keepaliveIdentifier, Message: "serverinfo", Name: "rust-big-brother"}
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := c.writeJSON(conn, keepalive); err != nil {
				c.logger.Debug("rcon keepalive failed", slog.String("error", err.Error()))
				return
			}
		}
	}
}

func (c *Client) writeJSON(conn *websocket.Conn, v any) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if err := conn.SetWriteDeadline(time.Now().Add(c.opts.WriteTimeout)); err != nil {
		return err
	}
	return conn.WriteJSON(v)
}

func (c *Client) setConn(conn *websocket.Conn) {
	c.connMu.Lock()
	c.conn = conn
	c.connMu.Unlock()
}

func (c *Client) currentConn() *websocket.Conn {
	c.connMu.Lock()
	defer c.connMu.Unlock()
	return c.conn
}

func (c *Client) dropPending(id int) {
	c.pendingMu.Lock()
	delete(c.pending, id)
	c.pendingMu.Unlock()
}

func (c *Client) deliverPending(msg Message) bool {
	c.pendingMu.Lock()
	ch, ok := c.pending[msg.Identifier]
	if ok {
		delete(c.pending, msg.Identifier)
	}
	c.pendingMu.Unlock()
	if !ok {
		return false
	}
	ch <- msg
	return true
}

func (c *Client) failPending(reason string) {
	c.pendingMu.Lock()
	pending := c.pending
	c.pending = make(map[int]chan Message)
	c.pendingMu.Unlock()
	for _, ch := range pending {
		select {
		case ch <- Message{Stacktrace: reason}:
		default:
		}
	}
}
