// Package steam is a small read-only client for the Steam Web API, used to fill
// in VAC/Game ban status, country and profile info for known players. It uses
// only the standard library, caches results in memory with a TTL and applies a
// simple rate limit between HTTP calls. The API key is held in the client and is
// never logged.
package steam

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	defaultBaseURL = "https://api.steampowered.com"
	bansPath       = "/ISteamUser/GetPlayerBans/v1/"
	summariesPath  = "/ISteamUser/GetPlayerSummaries/v2/"

	defaultTTL    = 10 * time.Minute
	defaultMinGap = 500 * time.Millisecond
	maxBatch      = 100
)

// Bans is the ban status for one player (ISteamUser/GetPlayerBans).
type Bans struct {
	SteamID          string `json:"SteamId"`
	CommunityBanned  bool   `json:"CommunityBanned"`
	VACBanned        bool   `json:"VACBanned"`
	NumberOfVACBans  int    `json:"NumberOfVACBans"`
	DaysSinceLastBan int    `json:"DaysSinceLastBan"`
	NumberOfGameBans int    `json:"NumberOfGameBans"`
	EconomyBan       string `json:"EconomyBan"`
}

// Summary is the public profile for one player (ISteamUser/GetPlayerSummaries).
type Summary struct {
	SteamID        string `json:"steamid"`
	PersonaName    string `json:"personaname"`
	ProfileURL     string `json:"profileurl"`
	Avatar         string `json:"avatar"`
	LocCountryCode string `json:"loccountrycode"`
}

type cached[T any] struct {
	val T
	at  time.Time
}

// Client talks to the Steam Web API. It is safe for concurrent use.
type Client struct {
	apiKey  string
	baseURL string
	hc      *http.Client
	ttl     time.Duration
	minGap  time.Duration

	mu       sync.Mutex
	bans     map[string]cached[Bans]
	summ     map[string]cached[Summary]
	nextCall time.Time
}

// New returns a client that authenticates with apiKey.
func New(apiKey string) *Client {
	return &Client{
		apiKey:  apiKey,
		baseURL: defaultBaseURL,
		hc:      &http.Client{Timeout: 15 * time.Second},
		ttl:     defaultTTL,
		minGap:  defaultMinGap,
		bans:    map[string]cached[Bans]{},
		summ:    map[string]cached[Summary]{},
	}
}

// GetPlayerBans returns ban status keyed by steamid. Fresh cache entries are
// reused; the rest are fetched in batches of up to 100.
func (c *Client) GetPlayerBans(ctx context.Context, steamIDs []string) (map[string]Bans, error) {
	result := map[string]Bans{}
	var missing []string

	now := time.Now()
	c.mu.Lock()
	for _, id := range dedupe(steamIDs) {
		if e, ok := c.bans[id]; ok && now.Sub(e.at) < c.ttl {
			result[id] = e.val
		} else {
			missing = append(missing, id)
		}
	}
	c.mu.Unlock()

	for _, batch := range chunk(missing, maxBatch) {
		var body struct {
			Players []Bans `json:"players"`
		}
		if err := c.fetch(ctx, bansPath, batch, &body); err != nil {
			return nil, err
		}
		c.mu.Lock()
		for _, p := range body.Players {
			c.bans[p.SteamID] = cached[Bans]{val: p, at: time.Now()}
			result[p.SteamID] = p
		}
		c.mu.Unlock()
	}
	return result, nil
}

// GetPlayerSummaries returns profile info keyed by steamid, using the cache and
// batching the same way as GetPlayerBans.
func (c *Client) GetPlayerSummaries(ctx context.Context, steamIDs []string) (map[string]Summary, error) {
	result := map[string]Summary{}
	var missing []string

	now := time.Now()
	c.mu.Lock()
	for _, id := range dedupe(steamIDs) {
		if e, ok := c.summ[id]; ok && now.Sub(e.at) < c.ttl {
			result[id] = e.val
		} else {
			missing = append(missing, id)
		}
	}
	c.mu.Unlock()

	for _, batch := range chunk(missing, maxBatch) {
		var body struct {
			Response struct {
				Players []Summary `json:"players"`
			} `json:"response"`
		}
		if err := c.fetch(ctx, summariesPath, batch, &body); err != nil {
			return nil, err
		}
		c.mu.Lock()
		for _, p := range body.Response.Players {
			c.summ[p.SteamID] = cached[Summary]{val: p, at: time.Now()}
			result[p.SteamID] = p
		}
		c.mu.Unlock()
	}
	return result, nil
}

// endpoint builds the request URL for a batch of steamids.
func (c *Client) endpoint(path string, steamIDs []string) string {
	q := url.Values{}
	q.Set("key", c.apiKey)
	q.Set("steamids", strings.Join(steamIDs, ","))
	return c.baseURL + path + "?" + q.Encode()
}

// fetch throttles, performs the GET and decodes the JSON body into out.
func (c *Client) fetch(ctx context.Context, path string, steamIDs []string, out any) error {
	if err := c.throttle(ctx); err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.endpoint(path, steamIDs), nil)
	if err != nil {
		return fmt.Errorf("steam request: %w", err)
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return fmt.Errorf("steam %s: %w", path, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("steam %s: unexpected status %d", path, resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("steam %s: decode: %w", path, err)
	}
	return nil
}

// throttle reserves the next call slot so requests are at least minGap apart.
func (c *Client) throttle(ctx context.Context) error {
	c.mu.Lock()
	wait := time.Until(c.nextCall)
	if wait < 0 {
		wait = 0
	}
	c.nextCall = time.Now().Add(wait + c.minGap)
	c.mu.Unlock()

	if wait <= 0 {
		return nil
	}
	t := time.NewTimer(wait)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// dedupe drops blank and repeated ids, preserving order.
func dedupe(ids []string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

// chunk splits ids into slices of at most size elements.
func chunk(ids []string, size int) [][]string {
	if len(ids) == 0 {
		return nil
	}
	var out [][]string
	for i := 0; i < len(ids); i += size {
		end := i + size
		if end > len(ids) {
			end = len(ids)
		}
		out = append(out, ids[i:end])
	}
	return out
}
