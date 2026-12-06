package applog

import (
	"fmt"
	"os/exec"
	"runtime"
)

// OpenPath opens path in the OS file manager. explorer.exe exits non-zero even
// on success, so the process is only started, not waited on.
func OpenPath(path string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("explorer", path)
	case "darwin":
		cmd = exec.Command("open", path)
	default:
		cmd = exec.Command("xdg-open", path)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("open %q: %w", path, err)
	}
	return nil
}
