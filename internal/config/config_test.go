package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// withConfigDir points os.UserConfigDir at a temp dir and returns the path
// config.json will live at.
func withConfigDir(t *testing.T) string {
	t.Helper()
	base := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", base)
	t.Setenv("APPDATA", base)
	t.Setenv("HOME", base)
	return filepath.Join(base, AppDir, "config.json")
}

func TestLoadCreatesDefaults(t *testing.T) {
	path := withConfigDir(t)
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("config.json not created: %v", err)
	}
	if got := cfg.Commands()["ban"]; got != "banid {steamid} {name} {reason}" {
		t.Errorf("default ban template = %q", got)
	}
	if cfg.PingInterval.D() != 30*time.Second {
		t.Errorf("PingInterval = %v", cfg.PingInterval.D())
	}
}

func TestLoadBackfillsCommandsAndKeepsCustom(t *testing.T) {
	path := withConfigDir(t)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	raw := `{"servers":[],"commands":{"ban":"oxide.ban {steamid}"}}`
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	cmds := cfg.Commands()
	if cmds["ban"] != "oxide.ban {steamid}" {
		t.Errorf("custom ban template overwritten: %q", cmds["ban"])
	}
	if cmds["unban"] != "unban {steamid}" || cmds["say"] != "say {text}" {
		t.Errorf("missing templates not backfilled: %v", cmds)
	}
}

func TestLoadFixesNonPositiveDurations(t *testing.T) {
	path := withConfigDir(t)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	raw := `{"ping_interval":"0s","reconnect_delay":"-5s","max_reconnect_delay":"1s","pong_timeout":"2m"}`
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	def := Defaults()
	if cfg.PingInterval != def.PingInterval {
		t.Errorf("PingInterval = %v, want default", cfg.PingInterval.D())
	}
	if cfg.ReconnectDelay != def.ReconnectDelay {
		t.Errorf("ReconnectDelay = %v, want default", cfg.ReconnectDelay.D())
	}
	if cfg.MaxReconnectDelay < cfg.ReconnectDelay {
		t.Errorf("MaxReconnectDelay %v < ReconnectDelay %v", cfg.MaxReconnectDelay.D(), cfg.ReconnectDelay.D())
	}
	if cfg.PongTimeout.D() != 2*time.Minute {
		t.Errorf("valid PongTimeout changed: %v", cfg.PongTimeout.D())
	}
}

func TestServersPersistAcrossLoads(t *testing.T) {
	path := withConfigDir(t)
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	s, err := cfg.AddServer("Main", "1.2.3.4:28016", "secret", false)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ActiveServerID() != s.ID {
		t.Errorf("first server should become active")
	}
	if _, err := os.Stat(path + ".tmp"); !os.IsNotExist(err) {
		t.Errorf("temp file left behind: %v", err)
	}

	again, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	list := again.List()
	if len(list) != 1 || list[0].Address != "1.2.3.4:28016" || list[0].Password != "secret" {
		t.Fatalf("servers after reload = %+v", list)
	}
	if again.ActiveServerID() != s.ID {
		t.Errorf("active id lost on reload")
	}
}

func TestLoadRejectsCorruptConfig(t *testing.T) {
	path := withConfigDir(t)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"servers":`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(); err == nil {
		t.Fatal("expected parse error for truncated config")
	}
}

func TestLanguagePersists(t *testing.T) {
	withConfigDir(t)
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.UILanguage() != "" {
		t.Errorf("fresh config language = %q, want empty", cfg.UILanguage())
	}
	if err := cfg.SetLanguage("de"); err == nil {
		t.Error("unsupported language accepted")
	}
	if err := cfg.SetLanguage("en"); err != nil {
		t.Fatal(err)
	}
	again, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if again.UILanguage() != "en" {
		t.Errorf("language after reload = %q", again.UILanguage())
	}
}
