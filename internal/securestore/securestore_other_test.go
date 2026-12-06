//go:build !windows

package securestore

import "testing"

// useTempDir points config.Dir() at a temp dir via XDG_CONFIG_HOME so tests do
// not touch the real user config directory.
func useTempDir(t *testing.T) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
}

func TestSetGet(t *testing.T) {
	useTempDir(t)
	if err := Set("k", "hello"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	got, err := Get("k")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got != "hello" {
		t.Fatalf("Get = %q, want %q", got, "hello")
	}
}

func TestOverwrite(t *testing.T) {
	useTempDir(t)
	if err := Set("k", "first"); err != nil {
		t.Fatalf("Set first: %v", err)
	}
	if err := Set("k", "second"); err != nil {
		t.Fatalf("Set second: %v", err)
	}
	got, err := Get("k")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got != "second" {
		t.Fatalf("Get = %q, want %q", got, "second")
	}
}

func TestGetMissing(t *testing.T) {
	useTempDir(t)
	got, err := Get("nope")
	if err != nil {
		t.Fatalf("Get missing: unexpected error %v", err)
	}
	if got != "" {
		t.Fatalf("Get missing = %q, want empty", got)
	}
}

func TestDelete(t *testing.T) {
	useTempDir(t)
	if err := Set("k", "v"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if err := Delete("k"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	got, err := Get("k")
	if err != nil {
		t.Fatalf("Get after delete: %v", err)
	}
	if got != "" {
		t.Fatalf("Get after delete = %q, want empty", got)
	}
	// Deleting a missing key is not an error.
	if err := Delete("k"); err != nil {
		t.Fatalf("Delete missing: %v", err)
	}
}
