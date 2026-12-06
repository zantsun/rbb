// Package securestore keeps small secrets (e.g. the Steam Web API key) in
// per-key files under the app's config directory. On Windows each value is
// encrypted with DPAPI before it touches disk; on other platforms it is only
// base64-encoded (see securestore_other.go) and relies on file permissions.
//
// Secrets are never logged and never returned to the frontend by callers.
package securestore

import (
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/zantsun/rbb/internal/config"
)

// secureDir returns config.Dir()+"/secure", creating it with 0700 perms.
func secureDir() (string, error) {
	base, err := config.Dir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, "secure")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("create secure dir %q: %w", dir, err)
	}
	return dir, nil
}

// keyPath maps a logical key to a file path. The key is hex-encoded so that any
// string is a safe filename and cannot escape the secure directory.
func keyPath(key string) (string, error) {
	dir, err := secureDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, hex.EncodeToString([]byte(key))), nil
}

// Set stores value under key, overwriting any previous value.
func Set(key, value string) error {
	path, err := keyPath(key)
	if err != nil {
		return err
	}
	blob, err := protect([]byte(value))
	if err != nil {
		return fmt.Errorf("protect secret: %w", err)
	}
	if err := os.WriteFile(path, blob, 0o600); err != nil {
		return fmt.Errorf("write secret: %w", err)
	}
	return nil
}

// Get returns the value for key, or "" and a nil error if it is not set.
func Get(key string) (string, error) {
	path, err := keyPath(key)
	if err != nil {
		return "", err
	}
	blob, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read secret: %w", err)
	}
	plain, err := unprotect(blob)
	if err != nil {
		return "", fmt.Errorf("unprotect secret: %w", err)
	}
	return string(plain), nil
}

// Delete removes the value for key. Missing keys are not an error.
func Delete(key string) error {
	path, err := keyPath(key)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("delete secret: %w", err)
	}
	return nil
}
