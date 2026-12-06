package main

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zantsun/rbb/internal/store"
)

func TestSanctionExpiry(t *testing.T) {
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		spec string
		want time.Duration // 0 = permanent (nil)
	}{
		{"1h", time.Hour},
		{"6h", 6 * time.Hour},
		{"1d", 24 * time.Hour},
		{"30d", 30 * 24 * time.Hour},
		{"permanent", 0},
		{"1ч", time.Hour},
		{"6ч", 6 * time.Hour},
		{"1д", 24 * time.Hour},
		{"7д", 7 * 24 * time.Hour},
		{"30 мин", 30 * time.Minute},
		{"2w", 14 * 24 * time.Hour},
		{"3600", time.Hour},
		{" 10M ", 10 * time.Minute},
		{"навсегда", 0},
		{"", 0},
		{"0", 0},
		{"abc", 0},
		{"5 лет", 0},
	}
	for _, tt := range tests {
		got := sanctionExpiry(now, tt.spec)
		switch {
		case tt.want == 0 && got != nil:
			t.Errorf("%q: want permanent, got %v", tt.spec, *got)
		case tt.want != 0 && got == nil:
			t.Errorf("%q: want %v, got permanent", tt.spec, tt.want)
		case tt.want != 0 && got.Sub(now) != tt.want:
			t.Errorf("%q: want %v, got %v", tt.spec, tt.want, got.Sub(now))
		}
	}
}

// The UI's time options (Players.svelte muteOptions/banOptions) must all parse.
func TestUITimeOptionsParse(t *testing.T) {
	now := time.Now()
	for _, spec := range []string{"1ч", "6ч", "1д", "7д"} {
		if sanctionExpiry(now, spec) == nil {
			t.Errorf("UI option %q is treated as permanent", spec)
		}
	}
}

func TestBuildCommandWithoutConfigUsesNoTemplate(t *testing.T) {
	a := NewApp()
	if got := a.BuildCommand("ban", map[string]string{"steamid": "1"}); got != "" {
		t.Errorf("BuildCommand without config = %q, want empty", got)
	}
}

func TestRunCommandWithoutConnection(t *testing.T) {
	a := NewApp()
	if _, err := a.RunCommand("serverinfo"); err == nil {
		t.Fatal("expected an error without an active connection")
	}
	if _, err := a.RunCommand("   "); err == nil {
		t.Fatal("expected an error for an empty command")
	}
}

func TestRepeatSanctionIsRefused(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "rbb.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	a := NewApp()
	a.store = st
	a.lang.Store("ru")

	now := time.Now()
	future := now.Add(time.Hour)
	past := now.Add(-time.Hour)
	add := func(steamID, typ string, exp *time.Time) {
		t.Helper()
		if _, err := st.AddSanction(store.Sanction{SteamID: steamID, Type: typ, IssuedAt: now, ExpiresAt: exp, Active: true}); err != nil {
			t.Fatal(err)
		}
	}
	add("muted", store.SanctionMute, &future)
	add("expired", store.SanctionMute, &past)
	add("banned", store.SanctionRBB, nil)

	if !a.hasActiveSanction("muted", store.SanctionMute) {
		t.Error("active mute not detected")
	}
	if a.hasActiveSanction("expired", store.SanctionMute) {
		t.Error("expired mute counted as active")
	}
	if a.hasActiveSanction("muted", store.SanctionRBB) {
		t.Error("mute counted as a ban")
	}
	if !a.hasActiveSanction("banned", store.SanctionRBB) {
		t.Error("permanent ban not detected")
	}

	// The repeat is refused before any command is sent (there is no connection).
	if err := a.MutePlayer("muted", "x", "1ч", ""); err == nil || !strings.Contains(err.Error(), "уже замучен") {
		t.Errorf("repeat mute err = %v", err)
	}
	if err := a.BanPlayer("banned", "x", "1д", ""); err == nil || !strings.Contains(err.Error(), "уже забанен") {
		t.Errorf("repeat ban err = %v", err)
	}
	// A fresh sanction gets past the guard and fails only on the missing connection.
	if err := a.BanPlayer("muted", "x", "1д", ""); err == nil || strings.Contains(err.Error(), "уже") {
		t.Errorf("first ban of a muted player err = %v", err)
	}
}

func TestMessagesHaveBothLanguages(t *testing.T) {
	for key, m := range messages {
		if m[0] == "" || m[1] == "" {
			t.Errorf("message %q lacks a translation: %q", key, m)
		}
	}
}

func TestTextFollowsLanguage(t *testing.T) {
	a := NewApp()
	if got := a.text("notConnected"); got != "not connected to the server" {
		t.Errorf("default language text = %q, want English", got)
	}
	a.lang.Store("ru")
	if got := a.text("notConnected"); got != "нет подключения к серверу" {
		t.Errorf("ru text = %q", got)
	}
}
