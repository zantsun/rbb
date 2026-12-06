package main

import (
	"errors"
	"sync/atomic"

	"github.com/zantsun/rbb/internal/tray"
)

// Backend texts the user can see: errors returned to the UI, the console echo
// prefix and the tray menu. Each entry is {ru, en}.
var messages = map[string][2]string{
	"emptyCommand":  {"пустая команда", "empty command"},
	"notConnected":  {"нет подключения к серверу", "not connected to the server"},
	"echoError":     {"Ошибка: ", "Error: "},
	"steamOff":      {"Steam Web API выключен", "Steam Web API is disabled"},
	"steamNoKey":    {"Steam API-ключ не задан", "Steam API key is not set"},
	"noSteamID":     {"не указан SteamID", "SteamID is missing"},
	"emptyMessage":  {"пустое сообщение", "empty message"},
	"alreadyMuted":  {"игрок уже замучен — снять можно во вкладке «Баны»", "the player is already muted — lift it on the Bans tab"},
	"alreadyBanned": {"игрок уже забанен — снять можно во вкладке «Баны»", "the player is already banned — lift it on the Bans tab"},
	"trayShow":      {"Показать", "Show"},
	"trayShowTip":   {"Открыть окно", "Open the window"},
	"trayQuit":      {"Выход", "Quit"},
	"trayQuitTip":   {"Закрыть приложение", "Exit the application"},
}

// text returns a message in the current UI language (English unless the UI
// chose Russian).
func (a *App) text(key string) string {
	m, ok := messages[key]
	if !ok {
		return key
	}
	if a.lang.Load() == "ru" {
		return m[0]
	}
	return m[1]
}

func (a *App) errorf(key string) error { return errors.New(a.text(key)) }

func (a *App) trayLabels() tray.Labels {
	return tray.Labels{
		Show:    a.text("trayShow"),
		ShowTip: a.text("trayShowTip"),
		Quit:    a.text("trayQuit"),
		QuitTip: a.text("trayQuitTip"),
	}
}

// SetLanguage switches the UI language: it is persisted, and backend messages
// and the tray menu follow it immediately.
func (a *App) SetLanguage(lang string) error {
	if a.cfg == nil {
		return errors.New("config not ready")
	}
	if err := a.cfg.SetLanguage(lang); err != nil {
		return err
	}
	a.lang.Store(lang)
	tray.SetLabels(a.trayLabels())
	return nil
}

// atomicString is a string safe for concurrent Load/Store.
type atomicString struct{ v atomic.Value }

func (s *atomicString) Load() string {
	v, _ := s.v.Load().(string)
	return v
}

func (s *atomicString) Store(v string) { s.v.Store(v) }
