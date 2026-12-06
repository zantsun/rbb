package parser

// Parsing for the two roster commands the app issues on demand: `playerlist`
// (online players, delivered as a JSON array by vanilla Rust) and `teaminfo`
// (team composition, delivered as free text whose exact shape varies by
// plugin). Both are best-effort: unknown or malformed input yields an empty
// result rather than an error, so a flaky server reply never breaks the UI.

import (
	"encoding/json"
	"regexp"
	"strings"
)

// OnlinePlayer is one entry from a `playerlist` reply.
type OnlinePlayer struct {
	SteamID          string  `json:"steamId"`
	Name             string  `json:"name"`
	Ping             int     `json:"ping"`
	Address          string  `json:"address"` // ip:port as reported
	IP               string  `json:"ip"`      // ip without the port
	ConnectedSeconds int     `json:"connectedSeconds"`
	Health           float64 `json:"health"`
}

// playerlistEntry mirrors the fields vanilla Rust emits for `playerlist`. The
// "Violation" field is misspelled "VoiationLevel" in Rust; we don't need it.
type playerlistEntry struct {
	SteamID          string  `json:"SteamID"`
	DisplayName      string  `json:"DisplayName"`
	Ping             int     `json:"Ping"`
	Address          string  `json:"Address"`
	ConnectedSeconds int     `json:"ConnectedSeconds"`
	Health           float64 `json:"Health"`
}

// ParsePlayerList parses a `playerlist` reply (a JSON array) into online
// players. A reply that is not a JSON array yields nil.
func ParsePlayerList(raw string) []OnlinePlayer {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	var entries []playerlistEntry
	if err := json.Unmarshal([]byte(raw), &entries); err != nil {
		return nil
	}
	out := make([]OnlinePlayer, 0, len(entries))
	for _, e := range entries {
		out = append(out, OnlinePlayer{
			SteamID:          e.SteamID,
			Name:             e.DisplayName,
			Ping:             e.Ping,
			Address:          e.Address,
			IP:               ipOf(e.Address),
			ConnectedSeconds: e.ConnectedSeconds,
			Health:           e.Health,
		})
	}
	return out
}

// ipOf strips the ":port" from an "ip:port" address, leaving the host.
func ipOf(addr string) string {
	if addr == "" {
		return ""
	}
	if i := strings.LastIndexByte(addr, ':'); i >= 0 {
		return addr[:i]
	}
	return addr
}

// TeamMember is one member of a team returned by `teaminfo`.
type TeamMember struct {
	SteamID string `json:"steamId"`
	Name    string `json:"name"`
	Leader  bool   `json:"leader"`
}

// steamID64 matches a 17-digit individual SteamID64 (they begin 7656119…).
var steamID64 = regexp.MustCompile(`7656119\d{10}`)

// leaderHint matches the words plugins use to flag the team leader.
var leaderHint = regexp.MustCompile(`(?i)leader|лидер|\(l\)|owner`)

// ParseTeamInfo parses a `teaminfo` reply into team members. The command's
// output is not standardised, so this scans line by line: any line carrying a
// SteamID64 becomes a member, the surrounding text (minus labels and the id)
// becomes the name, and a leader keyword on the line flags the leader.
// Duplicate ids collapse to one entry. Unparseable input yields nil.
func ParseTeamInfo(raw string) []TeamMember {
	var out []TeamMember
	seen := map[string]int{} // steamID -> index in out

	for _, line := range strings.Split(raw, "\n") {
		id := steamID64.FindString(line)
		if id == "" {
			continue
		}
		leader := leaderHint.MatchString(line)
		name := teamMemberName(line, id)

		if idx, ok := seen[id]; ok {
			// Merge: keep the first name, upgrade leader if any line says so.
			if leader {
				out[idx].Leader = true
			}
			if out[idx].Name == "" {
				out[idx].Name = name
			}
			continue
		}
		seen[id] = len(out)
		out = append(out, TeamMember{SteamID: id, Name: name, Leader: leader})
	}
	return out
}

// teamMemberName extracts a display name from a teaminfo line by removing the
// SteamID, common labels and surrounding punctuation.
func teamMemberName(line, id string) string {
	name := strings.Replace(line, id, "", 1)
	name = leaderHint.ReplaceAllString(name, "")
	// Drop leading labels like "Member:", "1.", "-", bullets and separators.
	name = strings.TrimLeft(name, " \t.-#:*>•|")
	// Cut a trailing label separator if the name still has one.
	name = strings.Trim(name, " \t:-|,")
	// Collapse a label such as "name:" that precedes the value.
	if i := strings.IndexByte(name, ':'); i >= 0 {
		if label := strings.ToLower(strings.TrimSpace(name[:i])); label == "name" || label == "ник" || label == "имя" {
			name = strings.TrimSpace(name[i+1:])
		}
	}
	return strings.TrimSpace(name)
}
