package rcon

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// fakeServer mimics Rust WebRCON: the password is the URL path, every command
// is answered with the same Identifier, and console lines are broadcast with
// Identifier 0.
type fakeServer struct {
	t        *testing.T
	password string
	srv      *httptest.Server

	mu    sync.Mutex
	conns []*websocket.Conn
}

func newFakeServer(t *testing.T, password string) *fakeServer {
	t.Helper()
	fs := &fakeServer{t: t, password: password}
	up := websocket.Upgrader{}
	fs.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.TrimPrefix(r.URL.Path, "/") != fs.password {
			http.Error(w, "bad password", http.StatusUnauthorized)
			return
		}
		conn, err := up.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		fs.mu.Lock()
		fs.conns = append(fs.conns, conn)
		fs.mu.Unlock()
		var writeMu sync.Mutex
		write := func(m Message) {
			writeMu.Lock()
			defer writeMu.Unlock()
			_ = conn.WriteJSON(m)
		}
		for {
			var cmd command
			if err := conn.ReadJSON(&cmd); err != nil {
				return
			}
			switch {
			case cmd.Message == "fail":
				write(Message{Identifier: cmd.Identifier, Message: "", Stacktrace: "boom"})
			case cmd.Message == "silent":
				// never answered: the caller's context must time out
			case strings.HasPrefix(cmd.Message, "broadcast "):
				write(Message{Identifier: 0, Type: "Generic", Message: strings.TrimPrefix(cmd.Message, "broadcast ")})
				write(Message{Identifier: cmd.Identifier, Message: "ok"})
			default:
				write(Message{Identifier: cmd.Identifier, Message: "resp:" + cmd.Message})
			}
		}
	}))
	t.Cleanup(fs.srv.Close)
	return fs
}

func (fs *fakeServer) addr() string { return strings.TrimPrefix(fs.srv.URL, "http://") }

// dropAll closes every live server-side connection, simulating a server restart.
func (fs *fakeServer) dropAll() {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	for _, c := range fs.conns {
		c.Close()
	}
	fs.conns = nil
}

func testOptions(addr, password string) Options {
	return Options{
		Address:           addr,
		Password:          password,
		ReconnectDelay:    20 * time.Millisecond,
		MaxReconnectDelay: 50 * time.Millisecond,
		WriteTimeout:      time.Second,
		PongTimeout:       5 * time.Second,
		PingInterval:      time.Hour,
	}
}

type recorder struct {
	mu   sync.Mutex
	msgs []Message
}

func (r *recorder) add(m Message) {
	r.mu.Lock()
	r.msgs = append(r.msgs, m)
	r.mu.Unlock()
}

func (r *recorder) texts() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]string, len(r.msgs))
	for i, m := range r.msgs {
		out[i] = m.Message
	}
	return out
}

// startClient runs a client against addr and stops it when the test ends.
func startClient(t *testing.T, opts Options) (*Client, *recorder) {
	t.Helper()
	c := New(opts, nil)
	rec := &recorder{}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		c.Run(ctx, rec.add)
		close(done)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
	return c, rec
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func cmdCtx(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	t.Cleanup(cancel)
	return ctx
}

func TestCommandRoundTrip(t *testing.T) {
	fs := newFakeServer(t, "secret")
	c, rec := startClient(t, testOptions(fs.addr(), "secret"))
	waitFor(t, "connect", c.Connected)

	got, err := c.Command(cmdCtx(t), "serverinfo")
	if err != nil {
		t.Fatal(err)
	}
	if got != "resp:serverinfo" {
		t.Errorf("response = %q", got)
	}
	if texts := rec.texts(); len(texts) != 0 {
		t.Errorf("command responses must not reach onMessage, got %q", texts)
	}
}

func TestConcurrentCommandsGetTheirOwnResponses(t *testing.T) {
	fs := newFakeServer(t, "secret")
	c, _ := startClient(t, testOptions(fs.addr(), "secret"))
	waitFor(t, "connect", c.Connected)

	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		cmd := "cmd" + string(rune('a'+i))
		wg.Add(1)
		go func() {
			defer wg.Done()
			got, err := c.Command(cmdCtx(t), cmd)
			if err != nil {
				t.Errorf("%s: %v", cmd, err)
				return
			}
			if got != "resp:"+cmd {
				t.Errorf("%s got %q", cmd, got)
			}
		}()
	}
	wg.Wait()
}

func TestBroadcastReachesOnMessage(t *testing.T) {
	fs := newFakeServer(t, "secret")
	c, rec := startClient(t, testOptions(fs.addr(), "secret"))
	waitFor(t, "connect", c.Connected)

	if _, err := c.Command(cmdCtx(t), "broadcast Rogue joined"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "broadcast", func() bool { return len(rec.texts()) == 1 })
	if got := rec.texts()[0]; got != "Rogue joined" {
		t.Errorf("broadcast = %q", got)
	}
}

func TestStacktraceIsAnError(t *testing.T) {
	fs := newFakeServer(t, "secret")
	c, _ := startClient(t, testOptions(fs.addr(), "secret"))
	waitFor(t, "connect", c.Connected)

	if _, err := c.Command(cmdCtx(t), "fail"); err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("err = %v, want stacktrace error", err)
	}
}

func TestCommandHonoursContext(t *testing.T) {
	fs := newFakeServer(t, "secret")
	c, _ := startClient(t, testOptions(fs.addr(), "secret"))
	waitFor(t, "connect", c.Connected)

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := c.Command(ctx, "silent"); err == nil {
		t.Fatal("expected a timeout")
	}
	c.pendingMu.Lock()
	n := len(c.pending)
	c.pendingMu.Unlock()
	if n != 0 {
		t.Errorf("%d pending entries leaked after timeout", n)
	}
}

func TestCommandWhenNotConnected(t *testing.T) {
	c := New(testOptions("127.0.0.1:1", "x"), nil)
	if _, err := c.Command(cmdCtx(t), "serverinfo"); err == nil {
		t.Fatal("expected an error without a connection")
	}
}

func TestWrongPasswordNeverConnects(t *testing.T) {
	fs := newFakeServer(t, "secret")
	c, _ := startClient(t, testOptions(fs.addr(), "wrong"))
	time.Sleep(150 * time.Millisecond)
	if c.Connected() {
		t.Fatal("connected with a wrong password")
	}
}

func TestReconnectsAfterDropAndFailsPending(t *testing.T) {
	fs := newFakeServer(t, "secret")
	c, _ := startClient(t, testOptions(fs.addr(), "secret"))
	waitFor(t, "connect", c.Connected)

	errc := make(chan error, 1)
	go func() {
		_, err := c.Command(cmdCtx(t), "silent")
		errc <- err
	}()
	waitFor(t, "pending command", func() bool {
		c.pendingMu.Lock()
		defer c.pendingMu.Unlock()
		return len(c.pending) == 1
	})

	fs.dropAll()
	select {
	case err := <-errc:
		if err == nil || !strings.Contains(err.Error(), "connection lost") {
			t.Errorf("pending command err = %v, want connection lost", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("pending command not failed on disconnect")
	}

	waitFor(t, "reconnect", c.Connected)
	if got, err := c.Command(cmdCtx(t), "serverinfo"); err != nil || got != "resp:serverinfo" {
		t.Fatalf("after reconnect: %q, %v", got, err)
	}
}

func TestRunStopsPromptlyOnCancel(t *testing.T) {
	fs := newFakeServer(t, "secret")
	opts := testOptions(fs.addr(), "secret")
	opts.PongTimeout = time.Minute
	c := New(opts, nil)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		c.Run(ctx, func(Message) {})
		close(done)
	}()
	waitFor(t, "connect", c.Connected)

	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Run did not return within 1s of cancel; the socket lingers until PongTimeout")
	}
	if c.Connected() {
		t.Error("still reported as connected after Run returned")
	}
}
