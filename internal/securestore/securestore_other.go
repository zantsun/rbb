//go:build !windows

package securestore

import "encoding/base64"

// protect/unprotect on non-Windows platforms only base64-encode the value; the
// secret is NOT encrypted. The file mode (0600) is the only protection. This is
// a development fallback for Linux/macOS — real secret encryption (DPAPI) is
// available only on Windows, the supported target platform.
func protect(data []byte) ([]byte, error) {
	return []byte(base64.StdEncoding.EncodeToString(data)), nil
}

func unprotect(data []byte) ([]byte, error) {
	return base64.StdEncoding.DecodeString(string(data))
}
