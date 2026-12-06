package logfile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zantsun/rbb/internal/parser"
)

func TestWriteSplitsStreams(t *testing.T) {
	dir := t.TempDir()
	w := New(dir, Options{MaxSizeMB: 1})
	defer w.Close()

	ts := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := w.Write(parser.Event{Kind: parser.KindConsole, Time: ts, Type: "Log", Text: "saved"}); err != nil {
		t.Fatal(err)
	}
	if err := w.Write(parser.Event{Kind: parser.KindChat, Time: ts, Username: "Bob", SteamID: "s1", Text: "hi"}); err != nil {
		t.Fatal(err)
	}
	w.Close()

	console, err := os.ReadFile(filepath.Join(dir, "console.log"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(console), "[Log] saved") {
		t.Errorf("console.log = %q", console)
	}
	chat, err := os.ReadFile(filepath.Join(dir, "chat.log"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(chat), "Bob (s1): hi") {
		t.Errorf("chat.log = %q", chat)
	}
}

func TestWriteAfterCloseIsDropped(t *testing.T) {
	dir := t.TempDir()
	w := New(dir, Options{MaxSizeMB: 1})
	ts := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := w.Write(parser.Event{Kind: parser.KindConsole, Time: ts, Text: "before"}); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := w.Write(parser.Event{Kind: parser.KindConsole, Time: ts, Text: "after"}); err != nil {
		t.Fatalf("write after close: %v", err)
	}
	console, err := os.ReadFile(filepath.Join(dir, "console.log"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(console), "after") {
		t.Errorf("write after Close reached the file: %q", console)
	}
}
