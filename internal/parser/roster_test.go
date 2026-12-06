package parser

import "testing"

func TestParsePlayerList(t *testing.T) {
	// A realistic vanilla Rust `playerlist` reply (JSON array).
	raw := `[
	  {"SteamID":"76561198000000021","OwnerSteamID":"0","DisplayName":"xXSniperXx","Ping":48,"Address":"194.85.210.54:52345","ConnectedSeconds":4821,"VoiationLevel":0.0,"CurrentLevel":0.0,"UnspentXp":0.0,"Health":85.5},
	  {"SteamID":"76561198000000022","OwnerSteamID":"0","DisplayName":"Rogue","Ping":72,"Address":"203.0.113.66:61200","ConnectedSeconds":120,"VoiationLevel":0.0,"CurrentLevel":0.0,"UnspentXp":0.0,"Health":100.0}
	]`
	got := ParsePlayerList(raw)
	if len(got) != 2 {
		t.Fatalf("len = %d, want 2 (%+v)", len(got), got)
	}
	p := got[0]
	if p.SteamID != "76561198000000021" || p.Name != "xXSniperXx" {
		t.Errorf("entry0 id/name = %q/%q", p.SteamID, p.Name)
	}
	if p.Ping != 48 || p.IP != "194.85.210.54" || p.Address != "194.85.210.54:52345" {
		t.Errorf("entry0 ping/ip = %d/%q", p.Ping, p.IP)
	}
	if p.ConnectedSeconds != 4821 || p.Health != 85.5 {
		t.Errorf("entry0 connected/health = %d/%v", p.ConnectedSeconds, p.Health)
	}
}

func TestParsePlayerListEmptyAndJunk(t *testing.T) {
	if got := ParsePlayerList(""); got != nil {
		t.Errorf("empty = %+v, want nil", got)
	}
	if got := ParsePlayerList("No players connected"); got != nil {
		t.Errorf("junk = %+v, want nil", got)
	}
	if got := ParsePlayerList("[]"); len(got) != 0 {
		t.Errorf("[] = %+v, want empty", got)
	}
}

func TestParseTeamInfo(t *testing.T) {
	// A plausible teaminfo roster: a leader line plus member lines.
	raw := `Team 2148
Leader: 76561198000000021 xXSniperXx
Members:
76561198000000021 xXSniperXx
76561198000000022 Rogue
76561198000000023 Mila`
	got := ParseTeamInfo(raw)
	if len(got) != 3 {
		t.Fatalf("len = %d, want 3 (%+v)", len(got), got)
	}
	if got[0].SteamID != "76561198000000021" || got[0].Name != "xXSniperXx" || !got[0].Leader {
		t.Errorf("member0 = %+v, want leader xXSniperXx", got[0])
	}
	if got[1].Name != "Rogue" || got[1].Leader {
		t.Errorf("member1 = %+v", got[1])
	}
	if got[2].SteamID != "76561198000000023" || got[2].Name != "Mila" {
		t.Errorf("member2 = %+v", got[2])
	}
}

func TestParseTeamInfoNoTeam(t *testing.T) {
	if got := ParseTeamInfo("Player is not in a team"); got != nil {
		t.Errorf("no team = %+v, want nil", got)
	}
}
