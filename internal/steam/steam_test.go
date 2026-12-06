package steam

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestEndpointURL(t *testing.T) {
	c := New("secret-key")
	c.baseURL = "https://example.test"
	got := c.endpoint(bansPath, []string{"1", "2", "3"})

	u, err := url.Parse(got)
	if err != nil {
		t.Fatalf("parse url: %v", err)
	}
	if u.Scheme != "https" || u.Host != "example.test" || u.Path != bansPath {
		t.Fatalf("unexpected base: %s", got)
	}
	if k := u.Query().Get("key"); k != "secret-key" {
		t.Fatalf("key = %q", k)
	}
	if s := u.Query().Get("steamids"); s != "1,2,3" {
		t.Fatalf("steamids = %q", s)
	}
}

func TestGetPlayerBansParse(t *testing.T) {
	var gotIDs string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != bansPath {
			t.Errorf("path = %s", r.URL.Path)
		}
		gotIDs = r.URL.Query().Get("steamids")
		w.Write([]byte(`{"players":[{"SteamId":"77","CommunityBanned":true,"VACBanned":true,"NumberOfVACBans":2,"DaysSinceLastBan":10,"NumberOfGameBans":1,"EconomyBan":"none"}]}`))
	}))
	defer srv.Close()

	c := New("k")
	c.baseURL = srv.URL
	c.minGap = 0

	res, err := c.GetPlayerBans(context.Background(), []string{"77"})
	if err != nil {
		t.Fatalf("GetPlayerBans: %v", err)
	}
	if gotIDs != "77" {
		t.Fatalf("sent steamids = %q", gotIDs)
	}
	b := res["77"]
	if !b.VACBanned || b.NumberOfVACBans != 2 || b.NumberOfGameBans != 1 || !b.CommunityBanned {
		t.Fatalf("unexpected bans: %+v", b)
	}
	if b.EconomyBan != "none" {
		t.Fatalf("economy ban = %q", b.EconomyBan)
	}
}

func TestGetPlayerSummariesParse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != summariesPath {
			t.Errorf("path = %s", r.URL.Path)
		}
		w.Write([]byte(`{"response":{"players":[{"steamid":"77","personaname":"Nick","profileurl":"https://steamcommunity.com/id/nick/","avatar":"https://img/av.jpg","loccountrycode":"DE"}]}}`))
	}))
	defer srv.Close()

	c := New("k")
	c.baseURL = srv.URL
	c.minGap = 0

	res, err := c.GetPlayerSummaries(context.Background(), []string{"77"})
	if err != nil {
		t.Fatalf("GetPlayerSummaries: %v", err)
	}
	s := res["77"]
	if s.PersonaName != "Nick" || s.LocCountryCode != "DE" || s.ProfileURL == "" || s.Avatar == "" {
		t.Fatalf("unexpected summary: %+v", s)
	}
}

func TestBansCacheHit(t *testing.T) {
	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Write([]byte(`{"players":[{"SteamId":"77","VACBanned":true}]}`))
	}))
	defer srv.Close()

	c := New("k")
	c.baseURL = srv.URL
	c.minGap = 0

	for i := 0; i < 3; i++ {
		if _, err := c.GetPlayerBans(context.Background(), []string{"77"}); err != nil {
			t.Fatalf("GetPlayerBans: %v", err)
		}
	}
	if calls != 1 {
		t.Fatalf("expected 1 HTTP call (cache), got %d", calls)
	}
}
