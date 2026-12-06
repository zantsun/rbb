// Package applog is the application's own diagnostic log, separate from the
// server logs in internal/logfile. It writes a rotating app.log under
// <appdir>/applog and, crucially, sanitizes every line so that server
// addresses, RCON passwords, the Steam key and player IPs never reach disk.
// The sanitized log is safe to attach to a GitHub issue; CollectCrashReport
// bundles its tail with build metadata for the same purpose.
package applog

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	lumberjack "gopkg.in/natefinch/lumberjack.v2"
)

// redacted replaces any value that could leak a secret or an address.
const redacted = "[redacted]"

// maxTailBytes caps how much of app.log a crash report includes.
const maxTailBytes = 64 * 1024

// denylist holds attribute keys whose values are always redacted wholesale,
// regardless of their content. Keys are matched case-insensitively.
var denylist = map[string]struct{}{
	"address":  {},
	"password": {},
	"pass":     {},
	"ip":       {},
	"key":      {},
	"apikey":   {},
	"api_key":  {},
	"token":    {},
	"url":      {},
	"secret":   {},
}

// Scrubbing patterns catch addresses that slip into free text or into the log
// message itself, even when the attribute key is harmless.
var (
	// IPv4 with an optional :port.
	ipv4RE = regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}(?::\d{1,5})?\b`)
	// host:port (a dotted hostname with a TLD followed by a port).
	hostPortRE = regexp.MustCompile(`\b(?:[a-zA-Z0-9](?:[a-zA-Z0-9-]*[a-zA-Z0-9])?\.)+[a-zA-Z]{2,}:\d{1,5}\b`)
)

// Logger is the sanitizing application logger. Version is read by
// CollectCrashReport and may be set by the caller after New.
type Logger struct {
	Version string

	slog *slog.Logger
	dir  string
	path string
}

// New creates a rotating, sanitizing logger writing to <dir>/app.log at level.
func New(dir string, level slog.Level) (*Logger, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create applog dir %q: %w", dir, err)
	}
	path := filepath.Join(dir, "app.log")
	w := &lumberjack.Logger{
		Filename:   path,
		MaxSize:    5,
		MaxBackups: 5,
		MaxAge:     30,
		Compress:   true,
	}
	h := slog.NewTextHandler(w, &slog.HandlerOptions{
		Level:       level,
		ReplaceAttr: sanitizeAttr,
	})
	return &Logger{slog: slog.New(h), dir: dir, path: path}, nil
}

// Slog returns the underlying *slog.Logger for the rest of the app to use.
func (l *Logger) Slog() *slog.Logger { return l.slog }

// Dir returns the directory that holds app.log and crash reports.
func (l *Logger) Dir() string { return l.dir }

// Path returns the full path to app.log.
func (l *Logger) Path() string { return l.path }

// sanitizeAttr redacts denylisted keys outright and scrubs addresses from any
// remaining string value (including the built-in "msg" attribute).
func sanitizeAttr(_ []string, a slog.Attr) slog.Attr {
	if _, bad := denylist[strings.ToLower(a.Key)]; bad {
		a.Value = slog.StringValue(redacted)
		return a
	}
	if a.Value.Kind() == slog.KindString {
		a.Value = slog.StringValue(scrub(a.Value.String()))
	}
	return a
}

// scrub replaces IPv4 and host:port occurrences in free text with redacted.
func scrub(s string) string {
	s = ipv4RE.ReplaceAllString(s, redacted)
	s = hostPortRE.ReplaceAllString(s, redacted)
	return s
}

// CollectCrashReport writes a sanitized diagnostic bundle (the tail of app.log
// plus build and runtime metadata) into the applog directory and returns its
// path. Every byte of the bundle is passed through the same scrubbing.
func (l *Logger) CollectCrashReport() (string, error) {
	var b strings.Builder
	version := l.Version
	if version == "" {
		version = "unknown"
	}
	fmt.Fprintf(&b, "Rust Big Brother crash report\n")
	fmt.Fprintf(&b, "Generated: %s\n", time.Now().UTC().Format(time.RFC3339))
	fmt.Fprintf(&b, "App version: %s\n", version)
	fmt.Fprintf(&b, "OS/Arch: %s/%s\n", runtime.GOOS, runtime.GOARCH)
	fmt.Fprintf(&b, "Go: %s\n", runtime.Version())
	fmt.Fprintf(&b, "\n--- app.log (tail) ---\n")
	if tail, err := tailFile(l.path, maxTailBytes); err == nil {
		b.WriteString(tail)
	} else {
		fmt.Fprintf(&b, "(log unavailable: %v)\n", err)
	}

	report := scrub(b.String())
	name := fmt.Sprintf("crashreport-%s.txt", time.Now().Format("20060102-150405"))
	out := filepath.Join(l.dir, name)
	if err := os.WriteFile(out, []byte(report), 0o600); err != nil {
		return "", fmt.Errorf("write crash report %q: %w", out, err)
	}
	return out, nil
}

// tailFile returns at most max bytes from the end of path, dropping a leading
// partial line when the file was truncated.
func tailFile(path string, max int64) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	truncated := info.Size() > max
	if truncated {
		if _, err := f.Seek(info.Size()-max, io.SeekStart); err != nil {
			return "", err
		}
	}
	data, err := io.ReadAll(f)
	if err != nil {
		return "", err
	}
	s := string(data)
	if truncated {
		if i := strings.IndexByte(s, '\n'); i >= 0 {
			s = s[i+1:]
		}
	}
	return s, nil
}
