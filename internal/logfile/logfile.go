// Package logfile persists console and chat lines to rotating files on disk.
// Each stream has its own file (console.log, chat.log); lumberjack handles
// size-based rotation and retention, so the archive stays bounded without a
// background goroutine.
package logfile

import (
	"fmt"
	"path/filepath"
	"sync"

	lumberjack "gopkg.in/natefinch/lumberjack.v2"

	"github.com/zantsun/rbb/internal/parser"
)

// Options controls rotation and retention. Zero values fall back to lumberjack
// defaults, but callers normally pass values from config.
type Options struct {
	MaxSizeMB  int
	MaxBackups int
	MaxAgeDays int
	Compress   bool
}

// Writer appends classified events to on-disk, rotating log files.
type Writer struct {
	mu      sync.Mutex
	closed  bool
	console *lumberjack.Logger
	chat    *lumberjack.Logger
}

// New creates a Writer that writes into dir, creating console.log and chat.log.
func New(dir string, opts Options) *Writer {
	mk := func(name string) *lumberjack.Logger {
		return &lumberjack.Logger{
			Filename:   filepath.Join(dir, name),
			MaxSize:    opts.MaxSizeMB,
			MaxBackups: opts.MaxBackups,
			MaxAge:     opts.MaxAgeDays,
			Compress:   opts.Compress,
		}
	}
	return &Writer{console: mk("console.log"), chat: mk("chat.log")}
}

// Write formats and appends a single event to its stream's file. Writes after
// Close are dropped: lumberjack would otherwise silently reopen the file.
func (w *Writer) Write(ev parser.Event) error {
	ts := ev.Time.Format("2006-01-02 15:04:05")

	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return nil
	}

	switch ev.Kind {
	case parser.KindChat:
		_, err := fmt.Fprintf(w.chat, "%s %s (%s): %s\n", ts, ev.Username, ev.SteamID, ev.Text)
		return err
	default:
		typ := ev.Type
		if typ == "" {
			typ = "Generic"
		}
		_, err := fmt.Fprintf(w.console, "%s [%s] %s\n", ts, typ, ev.Text)
		return err
	}
}

// Close flushes and closes both files.
func (w *Writer) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.closed = true
	err1 := w.console.Close()
	err2 := w.chat.Close()
	if err1 != nil {
		return err1
	}
	return err2
}
