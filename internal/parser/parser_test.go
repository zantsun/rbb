package parser

import (
	"testing"
	"time"

	"github.com/zantsun/rbb/internal/rcon"
)

func TestClassifyChat(t *testing.T) {
	now := time.Unix(1000, 0)
	msg := rcon.Message{
		Type:    "Chat",
		Message: `{"Channel":0,"Message":"hi admin","UserId":"76561198000000001","Username":"Alice","Time":1699999999}`,
	}
	ev := Classify(msg, now)
	if ev.Kind != KindChat {
		t.Fatalf("Kind = %v, want KindChat", ev.Kind)
	}
	if ev.Username != "Alice" || ev.SteamID != "76561198000000001" || ev.Text != "hi admin" {
		t.Fatalf("unexpected chat fields: %+v", ev)
	}
	if !ev.Time.Equal(time.Unix(1699999999, 0)) {
		t.Fatalf("Time = %v, want frame time", ev.Time)
	}
}

func TestClassifyConsole(t *testing.T) {
	now := time.Unix(1000, 0)
	ev := Classify(rcon.Message{Type: "Generic", Message: "server saved"}, now)
	if ev.Kind != KindConsole {
		t.Fatalf("Kind = %v, want KindConsole", ev.Kind)
	}
	if ev.Text != "server saved" || !ev.Time.Equal(now) {
		t.Fatalf("unexpected console fields: %+v", ev)
	}
}

func TestClassifyMalformedChatFallsBackToConsole(t *testing.T) {
	now := time.Unix(1000, 0)
	ev := Classify(rcon.Message{Type: "Chat", Message: "not json"}, now)
	if ev.Kind != KindConsole {
		t.Fatalf("Kind = %v, want KindConsole for malformed chat", ev.Kind)
	}
}
