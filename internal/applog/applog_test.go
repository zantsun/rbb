package applog

import (
	"log/slog"
	"os"
	"strings"
	"testing"
)

// secrets that must never appear in the sanitized log or a crash report.
const (
	secretAddr = "203.0.113.10:28016"
	secretPass = "sup3r-s3cret-pw"
	secretIP   = "9.8.7.6"
	secretHost = "rcon.example.com:28017"
	secretKey  = "steam-ABCDEF0123456789"
)

func writeSamples(t *testing.T, l *Logger) {
	t.Helper()
	log := l.Slog()
	// Denylisted attribute keys are redacted wholesale.
	log.Info("connect",
		slog.String("address", secretAddr),
		slog.String("password", secretPass),
		slog.String("key", secretKey),
		slog.String("ip", secretIP),
	)
	// Addresses embedded in free text / the message are scrubbed too.
	log.Warn("dialing "+secretHost+" from "+secretIP,
		slog.String("detail", "peer "+secretAddr),
	)
}

func assertClean(t *testing.T, content string) {
	t.Helper()
	for _, bad := range []string{secretAddr, secretPass, secretIP, secretHost, secretKey, "203.0.113.10", "example.com"} {
		if strings.Contains(content, bad) {
			t.Errorf("sanitized output leaked %q:\n%s", bad, content)
		}
	}
	if !strings.Contains(content, redacted) {
		t.Errorf("expected %q in output, got:\n%s", redacted, content)
	}
}

func TestLogSanitizes(t *testing.T) {
	l, err := New(t.TempDir(), slog.LevelDebug)
	if err != nil {
		t.Fatal(err)
	}
	writeSamples(t, l)

	data, err := os.ReadFile(l.Path())
	if err != nil {
		t.Fatal(err)
	}
	assertClean(t, string(data))
}

func TestCrashReportSanitizes(t *testing.T) {
	l, err := New(t.TempDir(), slog.LevelDebug)
	if err != nil {
		t.Fatal(err)
	}
	l.Version = "0.1.0"
	writeSamples(t, l)

	path, err := l.CollectCrashReport()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	report := string(data)
	assertClean(t, report)
	// Build metadata should survive scrubbing intact.
	if !strings.Contains(report, "App version: 0.1.0") {
		t.Errorf("crash report missing version:\n%s", report)
	}
	if !strings.Contains(report, "OS/Arch:") {
		t.Errorf("crash report missing OS/Arch:\n%s", report)
	}
}

func TestScrub(t *testing.T) {
	cases := map[string]bool{ // input -> should be redacted
		"1.2.3.4":                true,
		"1.2.3.4:28016":          true,
		"host.example.com:28016": true,
		"0.1.0":                  false, // app version, only three octets
		"plain message":          false,
	}
	for in, want := range cases {
		got := scrub(in)
		if (got != in) != want {
			t.Errorf("scrub(%q) = %q, redacted=%v want=%v", in, got, got != in, want)
		}
	}
}
