// Package config loads the desktop client's settings from a JSON file in the
// per-user config directory (%AppData%\RustBigBrother on Windows). It holds a
// list of Rust servers plus the id of the active one; connection timings and
// log rotation are global. There is no .env: this is a desktop app, and servers
// are added through the UI.
package config

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// AppDir is the per-user directory name holding config, logs and the database.
const AppDir = "RustBigBrother"

// Server is a single Rust server connection.
type Server struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Address  string `json:"address"` // host:port, e.g. 1.2.3.4:28016
	Password string `json:"password"`
	TLS      bool   `json:"tls"`
}

// Config is the whole settings file. Mutating methods persist on success.
type Config struct {
	mu sync.Mutex

	Servers  []Server `json:"servers"`
	ActiveID string   `json:"active_id"`

	// Connection behaviour (global).
	ReconnectDelay     Duration `json:"reconnect_delay"`
	MaxReconnectDelay  Duration `json:"max_reconnect_delay"`
	WriteTimeout       Duration `json:"write_timeout"`
	PongTimeout        Duration `json:"pong_timeout"`
	PingInterval       Duration `json:"ping_interval"`
	PlayerPollInterval Duration `json:"player_poll_interval"`

	// LogLevel is one of debug, info, warn, error.
	LogLevel string `json:"log_level"`

	// On-disk log rotation (console and chat files).
	LogMaxSizeMB  int  `json:"log_max_size_mb"`
	LogMaxBackups int  `json:"log_max_backups"`
	LogMaxAgeDays int  `json:"log_max_age_days"`
	LogCompress   bool `json:"log_compress"`

	// Desktop notifications on matching chat lines.
	NotifyEnabled  bool     `json:"notify_enabled"`
	NotifyKeywords []string `json:"notify_keywords"`

	// Hide the window to the tray on close instead of quitting.
	MinimizeToTray bool `json:"minimize_to_tray"`

	// Language is the UI language ("ru" or "en"); empty until the UI picks one
	// from the system language on first run.
	Language string `json:"language"`

	// CommandTemplates maps an action key (ban, mute, kick, say, ...) to a
	// command template with {steamid} {time} {reason} {name} {text}
	// placeholders. Exposed via the Commands/SetCommands accessors.
	CommandTemplates map[string]string `json:"commands"`

	// Steam Web API on/off flag. Only this flag lives in config.json; the API
	// key itself is kept in the OS secure store, never here.
	SteamOn bool `json:"steam_enabled"`
}

// defaultCommands returns the vanilla Rust command templates keyed by action.
func defaultCommands() map[string]string {
	return map[string]string{
		"playerlist": "playerlist",
		"teaminfo":   "teaminfo {steamid}",
		"ban":        "banid {steamid} {name} {reason}",
		"unban":      "unban {steamid}",
		"mute":       "mute {steamid} {time} {reason}",
		"unmute":     "unmute {steamid}",
		"kick":       "kick {steamid} {reason}",
		"say":        "say {text}",
	}
}

// Defaults returns a config with no servers and sensible global settings.
func Defaults() *Config {
	return &Config{
		Servers:            []Server{},
		ReconnectDelay:     Duration(5 * time.Second),
		MaxReconnectDelay:  Duration(60 * time.Second),
		WriteTimeout:       Duration(10 * time.Second),
		PongTimeout:        Duration(90 * time.Second),
		PingInterval:       Duration(30 * time.Second),
		PlayerPollInterval: Duration(15 * time.Second),
		LogLevel:           "info",
		LogMaxSizeMB:       10,
		LogMaxBackups:      20,
		LogMaxAgeDays:      90,
		LogCompress:        true,
		NotifyEnabled:      false,
		NotifyKeywords:     []string{"admin"},
		MinimizeToTray:     true,
		CommandTemplates:   defaultCommands(),
	}
}

// Dir returns the per-user application directory, creating it if needed.
func Dir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("locate user config dir: %w", err)
	}
	dir := filepath.Join(base, AppDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("create app dir %q: %w", dir, err)
	}
	return dir, nil
}

// Path returns the full path to config.json.
func Path() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.json"), nil
}

// Load reads config.json, creating it with defaults on first run.
func Load() (*Config, error) {
	path, err := Path()
	if err != nil {
		return nil, err
	}

	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		cfg := Defaults()
		if werr := cfg.saveTo(path); werr != nil {
			return nil, werr
		}
		return cfg, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read config %q: %w", path, err)
	}

	cfg := Defaults()
	if err := json.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parse config %q: %w", path, err)
	}
	if cfg.Servers == nil {
		cfg.Servers = []Server{}
	}
	if cfg.NotifyKeywords == nil {
		cfg.NotifyKeywords = []string{}
	}
	// Backfill missing default command templates so new keys appear on upgrade
	// without overwriting user customisations.
	if cfg.CommandTemplates == nil {
		cfg.CommandTemplates = map[string]string{}
	}
	for k, v := range defaultCommands() {
		if _, ok := cfg.CommandTemplates[k]; !ok {
			cfg.CommandTemplates[k] = v
		}
	}
	cfg.fixDurations()
	return cfg, nil
}

// fixDurations resets non-positive timings (e.g. a hand-edited "0s") to their
// defaults: a zero ping interval panics time.NewTicker and a zero reconnect
// delay would retry in a tight loop.
func (c *Config) fixDurations() {
	def := Defaults()
	for _, f := range []struct{ v, d *Duration }{
		{&c.ReconnectDelay, &def.ReconnectDelay},
		{&c.MaxReconnectDelay, &def.MaxReconnectDelay},
		{&c.WriteTimeout, &def.WriteTimeout},
		{&c.PongTimeout, &def.PongTimeout},
		{&c.PingInterval, &def.PingInterval},
		{&c.PlayerPollInterval, &def.PlayerPollInterval},
	} {
		if *f.v <= 0 {
			*f.v = *f.d
		}
	}
	if c.MaxReconnectDelay < c.ReconnectDelay {
		c.MaxReconnectDelay = c.ReconnectDelay
	}
}

// NotifySettings returns whether chat notifications are on and the keywords.
func (c *Config) NotifySettings() (bool, []string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	kw := make([]string, len(c.NotifyKeywords))
	copy(kw, c.NotifyKeywords)
	return c.NotifyEnabled, kw
}

// SetNotify updates notification settings and saves.
func (c *Config) SetNotify(enabled bool, keywords []string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.NotifyEnabled = enabled
	c.NotifyKeywords = append([]string{}, keywords...)
	return c.save()
}

// MinimizeToTrayEnabled reports whether closing the window hides it to the tray.
func (c *Config) MinimizeToTrayEnabled() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.MinimizeToTray
}

// SetMinimizeToTray updates the tray behaviour and saves.
func (c *Config) SetMinimizeToTray(v bool) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.MinimizeToTray = v
	return c.save()
}

// UILanguage returns the configured UI language ("" when not chosen yet).
func (c *Config) UILanguage() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.Language
}

// SetLanguage stores the UI language.
func (c *Config) SetLanguage(lang string) error {
	if lang != "ru" && lang != "en" {
		return fmt.Errorf("unsupported language %q", lang)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.Language = lang
	return c.save()
}

// Commands returns a copy of the command templates keyed by action.
func (c *Config) Commands() map[string]string {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make(map[string]string, len(c.CommandTemplates))
	for k, v := range c.CommandTemplates {
		out[k] = v
	}
	return out
}

// SetCommands replaces the command templates and saves.
func (c *Config) SetCommands(m map[string]string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	cp := make(map[string]string, len(m))
	for k, v := range m {
		cp[k] = v
	}
	c.CommandTemplates = cp
	return c.save()
}

// SteamEnabled reports whether the Steam Web API integration is turned on.
func (c *Config) SteamEnabled() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.SteamOn
}

// SetSteamEnabled toggles the Steam Web API integration and saves. The API key
// is stored separately in the secure store and is never written here.
func (c *Config) SetSteamEnabled(v bool) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.SteamOn = v
	return c.save()
}

// Active returns the active server and whether one is set.
func (c *Config) Active() (Server, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.find(c.ActiveID)
}

// List returns a copy of the server list.
func (c *Config) List() []Server {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]Server, len(c.Servers))
	copy(out, c.Servers)
	return out
}

// ActiveServerID returns the active server id.
func (c *Config) ActiveServerID() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.ActiveID
}

// AddServer appends a server, making it active if it is the first, and saves.
func (c *Config) AddServer(name, address, password string, tls bool) (Server, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if name == "" || address == "" {
		return Server{}, errors.New("name and address are required")
	}
	s := Server{ID: newID(), Name: name, Address: address, Password: password, TLS: tls}
	c.Servers = append(c.Servers, s)
	if c.ActiveID == "" {
		c.ActiveID = s.ID
	}
	return s, c.save()
}

// UpdateServer replaces a server's fields by id and saves.
func (c *Config) UpdateServer(id, name, address, password string, tls bool) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	for i := range c.Servers {
		if c.Servers[i].ID == id {
			c.Servers[i].Name = name
			c.Servers[i].Address = address
			c.Servers[i].Password = password
			c.Servers[i].TLS = tls
			return c.save()
		}
	}
	return fmt.Errorf("server %q not found", id)
}

// DeleteServer removes a server; if it was active, activates another and saves.
func (c *Config) DeleteServer(id string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	idx := -1
	for i := range c.Servers {
		if c.Servers[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return fmt.Errorf("server %q not found", id)
	}
	c.Servers = append(c.Servers[:idx], c.Servers[idx+1:]...)
	if c.ActiveID == id {
		c.ActiveID = ""
		if len(c.Servers) > 0 {
			c.ActiveID = c.Servers[0].ID
		}
	}
	return c.save()
}

// SetActive marks a server active and saves.
func (c *Config) SetActive(id string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.find(id); !ok {
		return fmt.Errorf("server %q not found", id)
	}
	c.ActiveID = id
	return c.save()
}

// find returns a server by id (caller holds the lock).
func (c *Config) find(id string) (Server, bool) {
	for _, s := range c.Servers {
		if s.ID == id {
			return s, true
		}
	}
	return Server{}, false
}

// save persists the config (caller holds the lock).
func (c *Config) save() error {
	path, err := Path()
	if err != nil {
		return err
	}
	return c.saveTo(path)
}

func (c *Config) saveTo(path string) error {
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return fmt.Errorf("encode config: %w", err)
	}
	// Write to a temp file and rename it over the config, so a crash mid-write
	// cannot leave a truncated config.json that blocks the next start.
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return fmt.Errorf("write config %q: %w", tmp, err)
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("replace config %q: %w", path, err)
	}
	return nil
}

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Duration is a time.Duration that marshals to/from a human string ("5s").
type Duration time.Duration

func (d Duration) MarshalJSON() ([]byte, error) {
	return json.Marshal(time.Duration(d).String())
}

func (d *Duration) UnmarshalJSON(b []byte) error {
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	switch val := v.(type) {
	case string:
		parsed, err := time.ParseDuration(val)
		if err != nil {
			return fmt.Errorf("invalid duration %q: %w", val, err)
		}
		*d = Duration(parsed)
	case float64:
		*d = Duration(time.Duration(val))
	default:
		return fmt.Errorf("invalid duration value %v", v)
	}
	return nil
}

// D returns the underlying time.Duration.
func (d Duration) D() time.Duration { return time.Duration(d) }
