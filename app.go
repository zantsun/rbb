package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/zantsun/rbb/internal/applog"
	"github.com/zantsun/rbb/internal/autostart"
	"github.com/zantsun/rbb/internal/command"
	"github.com/zantsun/rbb/internal/config"
	"github.com/zantsun/rbb/internal/logfile"
	"github.com/zantsun/rbb/internal/notify"
	"github.com/zantsun/rbb/internal/parser"
	"github.com/zantsun/rbb/internal/rcon"
	"github.com/zantsun/rbb/internal/securestore"
	"github.com/zantsun/rbb/internal/steam"
	"github.com/zantsun/rbb/internal/store"
	"github.com/zantsun/rbb/internal/tray"
)

// steamKeyName is the secure-store key under which the Steam Web API key lives.
const steamKeyName = "steam_api_key"

// App is the Wails-bound bridge between the core (rcon, store, logfile) and the
// Svelte frontend. One server is connected at a time; exported
// methods manage the server list and the active connection, and live
// console/chat lines are pushed to the frontend as "log" events.
type App struct {
	appCtx context.Context
	logger *slog.Logger
	appLog *applog.Logger // sanitized diagnostic log, nil until startup wires it

	cfg   *config.Config
	store *store.Store

	setupErr string // non-empty when store/config could not be prepared

	// lang is the UI language for backend messages ("ru" or "en").
	lang atomicString

	// actMu serialises ban/mute so a double click cannot record two sanctions.
	actMu sync.Mutex

	// Active connection and cached notify settings, guarded by mu.
	mu             sync.Mutex
	activeID       string
	client         *rcon.Client
	logs           *logfile.Writer
	cancel         context.CancelFunc
	notifyEnabled  bool
	notifyKeywords []string

	// steam is built lazily from the key in the secure store; nil until needed
	// and reset to nil whenever the key or the enabled flag changes.
	steam *steam.Client
}

// Build metadata surfaced in the footer.
const (
	appVersion = "0.1.0-beta"
	repoURL    = "https://github.com/zantsun/rbb"
	appAuthor  = "zantsun"
)

// NewApp constructs the app; wiring happens in startup.
func NewApp() *App {
	return &App{logger: slog.New(slog.NewTextHandler(os.Stdout, nil))}
}

// AppInfo returns build metadata for the footer (version, repo, author).
func (a *App) AppInfo() map[string]string {
	return map[string]string{"version": appVersion, "repo": repoURL, "author": appAuthor}
}

// LogLine is a log row in the shape the frontend consumes.
type LogLine struct {
	Kind     int    `json:"kind"` // 0 console, 1 chat
	Time     int64  `json:"time"` // unix millis
	Type     string `json:"type"`
	SteamID  string `json:"steamId"`
	Username string `json:"username"`
	Text     string `json:"text"`
}

// PlayerView is a known player as the frontend consumes it.
type PlayerView struct {
	SteamID     string `json:"steamId"`
	DisplayName string `json:"displayName"`
	FirstSeen   int64  `json:"firstSeen"`
	LastSeen    int64  `json:"lastSeen"`
	Color       string `json:"color"`
	Note        string `json:"note"`
}

// ServerView is a configured server without its password.
type ServerView struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Address string `json:"address"`
	TLS     bool   `json:"tls"`
	Active  bool   `json:"active"`
}

func (a *App) startup(ctx context.Context) {
	a.appCtx = ctx

	dir, err := config.Dir()
	if err != nil {
		a.setupErr = err.Error()
		a.logger.Error("app dir", slog.String("error", err.Error()))
		return
	}

	// Route logging to the sanitized, rotating app log; keep the stdout
	// fallback (set in NewApp) if it cannot be created.
	if al, lerr := applog.New(filepath.Join(dir, "applog"), slog.LevelInfo); lerr != nil {
		a.logger.Warn("init app log", slog.String("error", lerr.Error()))
	} else {
		al.Version = appVersion
		a.appLog = al
		a.logger = al.Slog()
	}

	dataDir := filepath.Join(dir, "data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		a.setupErr = err.Error()
		a.logger.Error("create data dir", slog.String("error", err.Error()))
		return
	}
	st, err := store.Open(filepath.Join(dataDir, "rbb.db"))
	if err != nil {
		a.setupErr = err.Error()
		a.logger.Error("open store", slog.String("error", err.Error()))
		return
	}
	a.store = st

	cfg, err := config.Load()
	if err != nil {
		a.setupErr = err.Error()
		a.logger.Error("load config", slog.String("error", err.Error()))
		return
	}
	a.cfg = cfg

	enabled, kw := cfg.NotifySettings()
	a.mu.Lock()
	a.notifyEnabled, a.notifyKeywords = enabled, kw
	a.mu.Unlock()

	a.lang.Store(cfg.UILanguage())

	go tray.Start(tray.Options{
		Tooltip: "Rust Big Brother",
		Labels:  a.trayLabels(),
		OnShow:  func() { wailsruntime.WindowShow(a.appCtx) },
		OnQuit:  func() { wailsruntime.Quit(a.appCtx) },
	})

	if id := cfg.ActiveServerID(); id != "" {
		a.connect(id)
	}
}

func (a *App) shutdown(context.Context) {
	tray.Stop()
	a.mu.Lock()
	defer a.mu.Unlock()
	a.disconnectLocked()
	if a.store != nil {
		a.store.Close()
	}
}

// connect switches the active connection to serverID, stopping any current one.
func (a *App) connect(serverID string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.connectLocked(serverID)
}

func (a *App) connectLocked(serverID string) {
	a.disconnectLocked()

	if a.cfg == nil {
		return
	}
	server, found := a.findServer(serverID)
	if !found {
		return
	}

	dir, err := config.Dir()
	if err != nil {
		a.logger.Error("app dir", slog.String("error", err.Error()))
		return
	}
	logDir := filepath.Join(dir, "logs", serverID)
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		a.logger.Warn("create log dir", slog.String("error", err.Error()))
	}
	a.logs = logfile.New(logDir, logfile.Options{
		MaxSizeMB:  a.cfg.LogMaxSizeMB,
		MaxBackups: a.cfg.LogMaxBackups,
		MaxAgeDays: a.cfg.LogMaxAgeDays,
		Compress:   a.cfg.LogCompress,
	})

	a.client = rcon.New(rcon.Options{
		Address:           server.Address,
		Password:          server.Password,
		TLS:               server.TLS,
		ReconnectDelay:    a.cfg.ReconnectDelay.D(),
		MaxReconnectDelay: a.cfg.MaxReconnectDelay.D(),
		WriteTimeout:      a.cfg.WriteTimeout.D(),
		PongTimeout:       a.cfg.PongTimeout.D(),
		PingInterval:      a.cfg.PingInterval.D(),
	}, a.logger)
	a.activeID = serverID

	runCtx, cancel := context.WithCancel(a.appCtx)
	a.cancel = cancel
	client := a.client
	sid := serverID
	go client.Run(runCtx, func(msg rcon.Message) { a.onMessage(sid, msg) })
}

// disconnectLocked stops the active connection (caller holds mu).
func (a *App) disconnectLocked() {
	if a.cancel != nil {
		a.cancel()
		a.cancel = nil
	}
	if a.logs != nil {
		a.logs.Close()
		a.logs = nil
	}
	a.client = nil
	a.activeID = ""
}

func (a *App) findServer(id string) (config.Server, bool) {
	for _, s := range a.cfg.List() {
		if s.ID == id {
			return s, true
		}
	}
	return config.Server{}, false
}

func (a *App) onMessage(serverID string, msg rcon.Message) {
	ev := parser.Classify(msg, time.Now())

	if a.store != nil {
		if err := a.store.InsertLog(serverID, ev); err != nil {
			a.logger.Warn("store log", slog.String("error", err.Error()))
		}
		if ev.Kind == parser.KindChat && ev.SteamID != "" {
			if err := a.store.SeePlayer(serverID, ev.SteamID, ev.Username, ev.Time); err != nil {
				a.logger.Warn("store player", slog.String("error", err.Error()))
			}
		}
	}

	// Only the currently active server is surfaced to the UI and written to the
	// log files: a.logs belongs to it, and a straggler frame from a just-replaced
	// connection must not land in the new server's files.
	a.mu.Lock()
	active := a.activeID == serverID
	logs := a.logs
	nEnabled := a.notifyEnabled
	nKw := a.notifyKeywords
	a.mu.Unlock()

	if active {
		a.writeLogFile(logs, ev)
		wailsruntime.EventsEmit(a.appCtx, "log", lineFromEvent(ev))
	}

	// Desktop notification on matching chat lines.
	if ev.Kind == parser.KindChat && nEnabled && notify.Match(ev.Text+" "+ev.Username, nKw) {
		title := "Rust Big Brother"
		if s, ok := a.findServer(serverID); ok {
			title = s.Name
		}
		msg := ev.Username + ": " + ev.Text
		go func() {
			if err := notify.Send(title, msg); err != nil {
				a.logger.Warn("notify", slog.String("error", err.Error()))
			}
		}()
	}
}

func (a *App) writeLogFile(logs *logfile.Writer, ev parser.Event) {
	if logs == nil {
		return
	}
	if err := logs.Write(ev); err != nil {
		a.logger.Warn("write log file", slog.String("error", err.Error()))
	}
}

func lineFromEvent(ev parser.Event) LogLine {
	return LogLine{
		Kind:     int(ev.Kind),
		Time:     ev.Time.UnixMilli(),
		Type:     ev.Type,
		SteamID:  ev.SteamID,
		Username: ev.Username,
		Text:     ev.Text,
	}
}

func (a *App) currentActiveID() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.activeID
}

// --- Methods bound to the frontend ---

// Status reports setup errors and the active connection state.
func (a *App) Status() map[string]any {
	a.mu.Lock()
	connected := a.client != nil && a.client.Connected()
	activeID := a.activeID
	a.mu.Unlock()

	name, address := "", ""
	if a.cfg != nil {
		if s, ok := a.findServer(activeID); ok {
			name, address = s.Name, s.Address
		}
	}
	return map[string]any{
		"connected":  connected,
		"activeId":   activeID,
		"activeName": name,
		"address":    address,
		"setupErr":   a.setupErr,
	}
}

// Servers returns the configured servers (without passwords).
func (a *App) Servers() []ServerView {
	if a.cfg == nil {
		return []ServerView{}
	}
	active := a.cfg.ActiveServerID()
	list := a.cfg.List()
	out := make([]ServerView, len(list))
	for i, s := range list {
		out[i] = ServerView{ID: s.ID, Name: s.Name, Address: s.Address, TLS: s.TLS, Active: s.ID == active}
	}
	return out
}

// AddServer adds a server; it becomes active (and connects) if it is the first.
func (a *App) AddServer(name, address, password string, tls bool) error {
	if a.cfg == nil {
		return errors.New("config not ready")
	}
	s, err := a.cfg.AddServer(strings.TrimSpace(name), strings.TrimSpace(address), password, tls)
	if err != nil {
		return err
	}
	if a.cfg.ActiveServerID() == s.ID {
		a.connect(s.ID)
	}
	return nil
}

// UpdateServer edits a server; the active one reconnects with new settings. An
// empty password keeps the current one (the UI never receives stored passwords).
func (a *App) UpdateServer(id, name, address, password string, tls bool) error {
	if a.cfg == nil {
		return errors.New("config not ready")
	}
	if password == "" {
		if existing, ok := a.findServer(id); ok {
			password = existing.Password
		}
	}
	if err := a.cfg.UpdateServer(id, strings.TrimSpace(name), strings.TrimSpace(address), password, tls); err != nil {
		return err
	}
	if a.currentActiveID() == id {
		a.connect(id)
	}
	return nil
}

// DeleteServer removes a server, switching the connection if it was active.
func (a *App) DeleteServer(id string) error {
	if a.cfg == nil {
		return errors.New("config not ready")
	}
	wasActive := a.currentActiveID() == id
	if err := a.cfg.DeleteServer(id); err != nil {
		return err
	}
	if wasActive {
		a.connect(a.cfg.ActiveServerID()) // "" disconnects cleanly
	}
	return nil
}

// SetActiveServer switches the active server and reconnects.
func (a *App) SetActiveServer(id string) error {
	if a.cfg == nil {
		return errors.New("config not ready")
	}
	if err := a.cfg.SetActive(id); err != nil {
		return err
	}
	a.connect(id)
	return nil
}

// SearchLogs returns recent lines for the active server, newest first.
func (a *App) SearchLogs(kind int, query string, both bool, limit int) ([]LogLine, error) {
	if a.store == nil {
		return nil, errors.New("store not ready")
	}
	rows, err := a.store.SearchLogs(a.currentActiveID(), parser.Kind(kind), strings.TrimSpace(query), both, limit)
	if err != nil {
		return nil, err
	}
	out := make([]LogLine, len(rows))
	for i, r := range rows {
		out[i] = LogLine{
			Kind:     int(r.Kind),
			Time:     r.Time.UnixMilli(),
			Type:     r.Type,
			SteamID:  r.SteamID,
			Username: r.Username,
			Text:     r.Text,
		}
	}
	return out, nil
}

// ListPlayers returns known players on the active server, most recent first.
func (a *App) ListPlayers() ([]PlayerView, error) {
	if a.store == nil {
		return nil, errors.New("store not ready")
	}
	players, err := a.store.ListPlayers(a.currentActiveID())
	if err != nil {
		return nil, err
	}
	out := make([]PlayerView, len(players))
	for i, p := range players {
		out[i] = PlayerView{
			SteamID:     p.SteamID,
			DisplayName: p.DisplayName,
			FirstSeen:   p.FirstSeen.UnixMilli(),
			LastSeen:    p.LastSeen.UnixMilli(),
			Color:       p.Color,
			Note:        p.Note,
		}
	}
	return out, nil
}

// SetPlayerNote stores a colour marker and comment for a player (global).
func (a *App) SetPlayerNote(steamID, color, note string) error {
	if a.store == nil {
		return errors.New("store not ready")
	}
	return a.store.SetNote(steamID, color, note, time.Now())
}

// RunCommand sends an RCON command to the active server and returns its
// response. The command and its response, or the error, are echoed into the
// console log so the operator sees them in the Console tab and they become
// searchable.
func (a *App) RunCommand(cmd string) (string, error) {
	return a.runCommand(cmd, true)
}

// runCommand is RunCommand with the console echo optional: background lookups
// (teaminfo on every player selection) would otherwise flood the console.
func (a *App) runCommand(cmd string, echo bool) (string, error) {
	cmd = strings.TrimSpace(cmd)
	if cmd == "" {
		return "", a.errorf("emptyCommand")
	}

	a.mu.Lock()
	client := a.client
	activeID := a.activeID
	a.mu.Unlock()

	var resp string
	var err error
	if client == nil || !client.Connected() {
		err = a.errorf("notConnected")
	} else {
		ctx, cancel := context.WithTimeout(a.appCtx, 10*time.Second)
		resp, err = client.Command(ctx, cmd)
		cancel()
	}

	if echo && activeID != "" {
		now := time.Now()
		a.echoConsole(activeID, parser.Event{Kind: parser.KindConsole, Time: now, Text: "> " + cmd})
		switch {
		case err != nil:
			a.echoConsole(activeID, parser.Event{Kind: parser.KindConsole, Time: now, Type: "Error", Text: a.text("echoError") + err.Error()})
		case resp != "":
			a.echoConsole(activeID, parser.Event{Kind: parser.KindConsole, Time: now, Text: resp})
		}
	}
	if err != nil {
		return "", err
	}
	return resp, nil
}

// echoConsole persists a synthetic console event and, when the server is the
// active one, writes it to the log file and emits it to the UI (mirroring
// onMessage's log path).
func (a *App) echoConsole(serverID string, ev parser.Event) {
	if a.store != nil {
		if err := a.store.InsertLog(serverID, ev); err != nil {
			a.logger.Warn("store log", slog.String("error", err.Error()))
		}
	}
	a.mu.Lock()
	active := a.activeID == serverID
	logs := a.logs
	a.mu.Unlock()
	if active {
		a.writeLogFile(logs, ev)
		wailsruntime.EventsEmit(a.appCtx, "log", lineFromEvent(ev))
	}
}

// BuildCommand expands the configured template for an action key exactly as
// the action itself will, so the confirm dialog previews the real command.
func (a *App) BuildCommand(key string, vars map[string]string) string {
	return command.Build(a.commandTemplate(key, ""), vars)
}

// GetCommands returns the configurable command templates keyed by action.
func (a *App) GetCommands() map[string]string {
	if a.cfg == nil {
		return map[string]string{}
	}
	return a.cfg.Commands()
}

// SetCommands replaces the configurable command templates.
func (a *App) SetCommands(m map[string]string) error {
	if a.cfg == nil {
		return errors.New("config not ready")
	}
	return a.cfg.SetCommands(m)
}

// GetSettings returns notification, autostart and tray settings for the UI.
func (a *App) GetSettings() map[string]any {
	enabled, kw := false, []string{}
	minTray := true
	if a.cfg != nil {
		enabled, kw = a.cfg.NotifySettings()
		minTray = a.cfg.MinimizeToTrayEnabled()
	}
	auto, _ := autostart.Enabled()
	return map[string]any{
		"notifyEnabled":  enabled,
		"notifyKeywords": kw,
		"autostart":      auto,
		"minimizeToTray": minTray,
		"language":       a.lang.Load(),
	}
}

// SetNotify updates chat notification settings.
func (a *App) SetNotify(enabled bool, keywords []string) error {
	if a.cfg == nil {
		return errors.New("config not ready")
	}
	if err := a.cfg.SetNotify(enabled, keywords); err != nil {
		return err
	}
	a.mu.Lock()
	a.notifyEnabled = enabled
	a.notifyKeywords = append([]string{}, keywords...)
	a.mu.Unlock()
	return nil
}

// SetAutostart registers or removes launch at Windows login.
func (a *App) SetAutostart(enabled bool) error {
	if enabled {
		return autostart.Enable()
	}
	return autostart.Disable()
}

// SetMinimizeToTray controls whether closing the window hides it to the tray.
// Takes effect on next launch.
func (a *App) SetMinimizeToTray(v bool) error {
	if a.cfg == nil {
		return errors.New("config not ready")
	}
	return a.cfg.SetMinimizeToTray(v)
}

// OpenLogsFolder opens the application log directory in the OS file manager.
func (a *App) OpenLogsFolder() error {
	if a.appLog == nil {
		return errors.New("application log not ready")
	}
	return applog.OpenPath(a.appLog.Dir())
}

// CollectCrashReport writes a sanitized diagnostic bundle and returns its path.
func (a *App) CollectCrashReport() (string, error) {
	if a.appLog == nil {
		return "", errors.New("application log not ready")
	}
	return a.appLog.CollectCrashReport()
}

// --- Steam Web API ---

// steamClient returns the lazily-built Steam client, or an error if the
// integration is off or no key is stored. The key is read from the secure store
// and never logged.
func (a *App) steamClient() (*steam.Client, error) {
	if a.cfg == nil {
		return nil, errors.New("config not ready")
	}
	if !a.cfg.SteamEnabled() {
		return nil, a.errorf("steamOff")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.steam != nil {
		return a.steam, nil
	}
	key, err := securestore.Get(steamKeyName)
	if err != nil {
		return nil, fmt.Errorf("read steam key: %w", err)
	}
	if key == "" {
		return nil, a.errorf("steamNoKey")
	}
	a.steam = steam.New(key)
	return a.steam, nil
}

// GetSteamSettings reports whether the integration is on and whether a key is
// stored. The key itself is never returned.
func (a *App) GetSteamSettings() map[string]any {
	enabled := false
	if a.cfg != nil {
		enabled = a.cfg.SteamEnabled()
	}
	hasKey := false
	if key, err := securestore.Get(steamKeyName); err == nil && key != "" {
		hasKey = true
	}
	return map[string]any{"enabled": enabled, "hasKey": hasKey}
}

// SetSteamEnabled toggles the integration; disabling drops the cached client.
func (a *App) SetSteamEnabled(enabled bool) error {
	if a.cfg == nil {
		return errors.New("config not ready")
	}
	if err := a.cfg.SetSteamEnabled(enabled); err != nil {
		return err
	}
	a.mu.Lock()
	if !enabled {
		a.steam = nil
	}
	a.mu.Unlock()
	return nil
}

// SetSteamKey stores the API key in the secure store; an empty string clears it.
// The key is never logged or returned to the frontend.
func (a *App) SetSteamKey(key string) error {
	key = strings.TrimSpace(key)
	a.mu.Lock()
	a.steam = nil // rebuild with the new key on next use
	a.mu.Unlock()
	if key == "" {
		return securestore.Delete(steamKeyName)
	}
	return securestore.Set(steamKeyName, key)
}

// RefreshPlayerSteam fetches ban status and profile info for the given steamids
// and returns a frontend-friendly object per id (bans + summary merged).
func (a *App) RefreshPlayerSteam(steamIDs []string) (map[string]any, error) {
	client, err := a.steamClient()
	if err != nil {
		return nil, err
	}
	ctx := a.appCtx
	if ctx == nil {
		ctx = context.Background()
	}
	bans, err := client.GetPlayerBans(ctx, steamIDs)
	if err != nil {
		return nil, err
	}
	summ, err := client.GetPlayerSummaries(ctx, steamIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[string]any, len(steamIDs))
	for _, id := range steamIDs {
		b := bans[id]
		s := summ[id]
		out[id] = map[string]any{
			"vacBanned":       b.VACBanned,
			"numVacBans":      b.NumberOfVACBans,
			"numGameBans":     b.NumberOfGameBans,
			"communityBanned": b.CommunityBanned,
			"country":         s.LocCountryCode,
			"profileUrl":      s.ProfileURL,
			"personaName":     s.PersonaName,
			"avatar":          s.Avatar,
		}
	}
	return out, nil
}

// --- Roster, admin actions and bans ---

// BanView is a sanction in the shape the Bans tab consumes. ExpiresAt is unix
// millis, or 0 for a permanent sanction, so the UI computes the remainder.
type BanView struct {
	ID        int64  `json:"id"`
	SteamID   string `json:"steamId"`
	Name      string `json:"name"`
	Type      string `json:"type"` // RBB | VAC | GAME
	IssuedAt  int64  `json:"issuedAt"`
	ExpiresAt int64  `json:"expiresAt"` // 0 = permanent
	Reason    string `json:"reason"`
	Active    bool   `json:"active"`
}

// commandTemplate returns the configured template for an action key, falling
// back to def when config is unavailable or the template is blank.
func (a *App) commandTemplate(key, def string) string {
	if a.cfg == nil {
		return def
	}
	if t, ok := a.cfg.Commands()[key]; ok && strings.TrimSpace(t) != "" {
		return t
	}
	return def
}

// RefreshOnlinePlayers queries the server's player list on demand (never on a
// timer) and returns the parsed online players. The query is echoed to the
// console like any other command.
func (a *App) RefreshOnlinePlayers() ([]parser.OnlinePlayer, error) {
	resp, err := a.RunCommand(a.commandTemplate("playerlist", "playerlist"))
	if err != nil {
		return nil, err
	}
	players := parser.ParsePlayerList(resp)
	if players == nil {
		players = []parser.OnlinePlayer{}
	}
	return players, nil
}

// TeamInfo requests a player's team composition and returns the parsed members.
func (a *App) TeamInfo(steamID string) ([]parser.TeamMember, error) {
	steamID = strings.TrimSpace(steamID)
	if steamID == "" {
		return nil, a.errorf("noSteamID")
	}
	cmd := command.Build(a.commandTemplate("teaminfo", "teaminfo {steamid}"),
		map[string]string{"steamid": steamID})
	// Not echoed: the UI fetches teams in the background on player selection.
	resp, err := a.runCommand(cmd, false)
	if err != nil {
		return nil, err
	}
	members := parser.ParseTeamInfo(resp)
	if members == nil {
		members = []parser.TeamMember{}
	}
	return members, nil
}

// SayChat sends a message to the in-game chat as the server.
func (a *App) SayChat(text string) error {
	text = strings.TrimSpace(text)
	if text == "" {
		return a.errorf("emptyMessage")
	}
	cmd := command.Build(a.commandTemplate("say", "say {text}"),
		map[string]string{"text": text})
	_, err := a.RunCommand(cmd)
	return err
}

// MutePlayer mutes a player and records the mute. The time spec (e.g. "6h" or
// its Russian form) feeds the command template verbatim and is also parsed
// into an expiry for the stored sanction.
func (a *App) MutePlayer(steamID, name, timeSpec, reason string) error {
	return a.actAndRecord("mute", "mute {steamid} {time} {reason}",
		store.SanctionMute, steamID, name, timeSpec, reason)
}

// BanPlayer bans a player and records an RBB sanction.
func (a *App) BanPlayer(steamID, name, timeSpec, reason string) error {
	return a.actAndRecord("ban", "banid {steamid} {name} {reason}",
		store.SanctionRBB, steamID, name, timeSpec, reason)
}

// actAndRecord builds and runs an action command, then records the sanction.
func (a *App) actAndRecord(key, def, sanctionType, steamID, name, timeSpec, reason string) error {
	steamID = strings.TrimSpace(steamID)
	if steamID == "" {
		return a.errorf("noSteamID")
	}
	a.actMu.Lock()
	defer a.actMu.Unlock()
	if a.hasActiveSanction(steamID, sanctionType) {
		if sanctionType == store.SanctionMute {
			return a.errorf("alreadyMuted")
		}
		return a.errorf("alreadyBanned")
	}
	cmd := command.Build(a.commandTemplate(key, def), map[string]string{
		"steamid": steamID,
		"name":    name,
		"time":    strings.TrimSpace(timeSpec),
		"reason":  reason,
	})
	if _, err := a.RunCommand(cmd); err != nil {
		return err
	}
	if a.store != nil {
		now := time.Now()
		_, err := a.store.AddSanction(store.Sanction{
			ServerID:  a.currentActiveID(),
			SteamID:   steamID,
			Name:      name,
			Type:      sanctionType,
			IssuedAt:  now,
			ExpiresAt: sanctionExpiry(now, timeSpec),
			Reason:    reason,
			Active:    true,
		})
		if err != nil {
			a.logger.Warn("record sanction", slog.String("error", err.Error()))
		}
	}
	return nil
}

// hasActiveSanction reports whether the player already has an in-force (active
// and unexpired) sanction of the given type on the current server.
func (a *App) hasActiveSanction(steamID, sanctionType string) bool {
	if a.store == nil {
		return false
	}
	rows, err := a.store.ListSanctions(a.currentActiveID(), true)
	if err != nil {
		return false
	}
	now := time.Now()
	for _, s := range rows {
		if s.SteamID == steamID && s.Type == sanctionType && (s.ExpiresAt == nil || s.ExpiresAt.After(now)) {
			return true
		}
	}
	return false
}

// UnmutePlayer lifts a mute: it runs the unmute command and marks the player's
// active mute sanctions inactive.
func (a *App) UnmutePlayer(steamID string) error {
	steamID = strings.TrimSpace(steamID)
	if steamID == "" {
		return a.errorf("noSteamID")
	}
	cmd := command.Build(a.commandTemplate("unmute", "unmute {steamid}"),
		map[string]string{"steamid": steamID})
	if _, err := a.RunCommand(cmd); err != nil {
		return err
	}
	if a.store != nil {
		if _, err := a.store.DeactivateSanctions(a.currentActiveID(), steamID, store.SanctionMute); err != nil {
			a.logger.Warn("deactivate mute", slog.String("error", err.Error()))
		}
	}
	return nil
}

// KickPlayer kicks a player. A kick is not a lasting sanction, so nothing is
// recorded in the store.
func (a *App) KickPlayer(steamID, reason string) error {
	steamID = strings.TrimSpace(steamID)
	if steamID == "" {
		return a.errorf("noSteamID")
	}
	cmd := command.Build(a.commandTemplate("kick", "kick {steamid} {reason}"),
		map[string]string{"steamid": steamID, "reason": reason})
	_, err := a.RunCommand(cmd)
	return err
}

// ListBans returns the active sanctions (bans and mutes) for the current
// server. The Bans tab is the only place they are lifted, and the Players tab
// derives its banned/muted state from this list.
func (a *App) ListBans() ([]BanView, error) {
	if a.store == nil {
		return nil, errors.New("store not ready")
	}
	rows, err := a.store.ListSanctions(a.currentActiveID(), true)
	if err != nil {
		return nil, err
	}
	out := make([]BanView, 0, len(rows))
	for _, s := range rows {
		bv := BanView{
			ID:       s.ID,
			SteamID:  s.SteamID,
			Name:     s.Name,
			Type:     s.Type,
			IssuedAt: s.IssuedAt.UnixMilli(),
			Reason:   s.Reason,
			Active:   s.Active,
		}
		if s.ExpiresAt != nil {
			bv.ExpiresAt = s.ExpiresAt.UnixMilli()
		}
		out = append(out, bv)
	}
	return out, nil
}

// RemoveBan lifts a ban or mute early: it sends the unban/unmute command (when
// the sanction carries a SteamID) and marks the stored sanction inactive.
func (a *App) RemoveBan(id int64) error {
	if a.store == nil {
		return errors.New("store not ready")
	}
	sn, err := a.store.GetSanction(id)
	if err != nil {
		return err
	}
	// Only app-issued bans and mutes are lifted on the server; external VAC/Game
	// rows are informational and just leave the local record.
	if sn.SteamID != "" {
		var cmd string
		switch sn.Type {
		case store.SanctionRBB:
			cmd = command.Build(a.commandTemplate("unban", "unban {steamid}"),
				map[string]string{"steamid": sn.SteamID})
		case store.SanctionMute:
			cmd = command.Build(a.commandTemplate("unmute", "unmute {steamid}"),
				map[string]string{"steamid": sn.SteamID})
		}
		if cmd != "" {
			if _, err := a.RunCommand(cmd); err != nil {
				return err
			}
		}
	}
	return a.store.RemoveSanction(id)
}

// durationSpec matches a number followed by an optional unit, e.g. "7d",
// "6h", "3600". A bare number is seconds (Rust's own convention for mutes).
var durationSpec = regexp.MustCompile(`^(\d+)\s*([a-zа-я]*)$`)

// sanctionExpiry turns a UI time spec into an absolute expiry, or nil for a
// permanent sanction. It accepts units s/m/h/d/w (English and Russian) and a
// bare number of seconds; unrecognised input is treated as permanent.
func sanctionExpiry(now time.Time, spec string) *time.Time {
	spec = strings.ToLower(strings.TrimSpace(spec))
	switch spec {
	case "", "0", "навсегда", "перманентно", "forever", "perm", "permanent":
		return nil
	}
	m := durationSpec.FindStringSubmatch(spec)
	if m == nil {
		return nil
	}
	n, err := strconv.Atoi(m[1])
	if err != nil || n <= 0 {
		return nil
	}
	var unit time.Duration
	switch m[2] {
	case "", "s", "sec", "с", "сек":
		unit = time.Second
	case "m", "min", "м", "мин":
		unit = time.Minute
	case "h", "hr", "ч", "час":
		unit = time.Hour
	case "d", "д", "дн":
		unit = 24 * time.Hour
	case "w", "н", "нед":
		unit = 7 * 24 * time.Hour
	default:
		return nil
	}
	t := now.Add(time.Duration(n) * unit)
	return &t
}
