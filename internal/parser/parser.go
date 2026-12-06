// Package parser turns raw WebRCON frames into typed events the UI consumes.
//
// Rust delivers chat as frames with Type "Chat" whose Message field is itself a
// JSON object (channel, sender, text, ...). Everything else is a console line.
package parser

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/zantsun/rbb/internal/rcon"
)

// Kind distinguishes a chat line from an ordinary console line.
type Kind int

const (
	KindConsole Kind = iota
	KindChat
)

// Event is a classified log line ready for storage and display.
type Event struct {
	Kind Kind
	Time time.Time

	// Console fields.
	Text string // console text, or the chat message body for chat events
	Type string // raw WebRCON frame type (Generic, Log, Warning, Error, ...)

	// Chat fields (set when Kind == KindChat).
	Channel  int
	SteamID  string
	Username string
}

// chatFrame is the JSON payload Rust puts inside a "Chat" frame's Message.
type chatFrame struct {
	Channel  int    `json:"Channel"`
	Message  string `json:"Message"`
	UserID   string `json:"UserId"`
	Username string `json:"Username"`
	Color    string `json:"Color"`
	Time     int64  `json:"Time"`
}

// Classify converts a raw frame into an Event. The receive time is passed in so
// callers control the clock (and tests stay deterministic).
func Classify(msg rcon.Message, now time.Time) Event {
	if strings.EqualFold(msg.Type, "Chat") {
		var cf chatFrame
		if err := json.Unmarshal([]byte(msg.Message), &cf); err == nil && cf.Username != "" {
			ts := now
			if cf.Time > 0 {
				ts = time.Unix(cf.Time, 0)
			}
			return Event{
				Kind:     KindChat,
				Time:     ts,
				Text:     cf.Message,
				Type:     msg.Type,
				Channel:  cf.Channel,
				SteamID:  cf.UserID,
				Username: cf.Username,
			}
		}
		// Malformed chat frame: fall through and treat it as console text.
	}

	return Event{
		Kind: KindConsole,
		Time: now,
		Text: msg.Message,
		Type: msg.Type,
	}
}
