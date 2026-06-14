package nba_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/tamnd/nba-cli/nba"
)

// nba_test.go covers the HTTP client behavior using httptest servers.
// No real network calls are made here.

func makeResultSet(name string, headers []string, rows [][]interface{}) map[string]interface{} {
	return map[string]interface{}{
		"resultSets": []interface{}{
			map[string]interface{}{
				"name":    name,
				"headers": headers,
				"rowSet":  rows,
			},
		},
	}
}

func TestGetSetsNBAHeaders(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			t.Error("missing User-Agent header")
		}
		if r.Header.Get("Referer") != "https://www.nba.com" {
			t.Errorf("Referer = %q, want https://www.nba.com", r.Header.Get("Referer"))
		}
		if r.Header.Get("Origin") != "https://www.nba.com" {
			t.Errorf("Origin = %q, want https://www.nba.com", r.Header.Get("Origin"))
		}
		if r.Header.Get("Accept") == "" {
			t.Error("missing Accept header")
		}
		w.Write([]byte(`{}`))
	}))
	defer srv.Close()

	c := nba.NewClient()
	c.Rate = 0
	_, _ = c.Get(context.Background(), srv.URL)
}

func TestGetRetriesOn503(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if hits < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Write([]byte(`{"resultSets":[]}`))
	}))
	defer srv.Close()

	c := nba.NewClient()
	c.Rate = 0
	c.Retries = 5

	start := time.Now()
	body, err := c.Get(context.Background(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) == "" {
		t.Error("expected non-empty body after retries")
	}
	if hits != 3 {
		t.Errorf("server saw %d hits, want 3", hits)
	}
	if time.Since(start) < 500*time.Millisecond {
		t.Error("retries did not back off")
	}
}

func TestGetNoRetryOn404(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	c := nba.NewClient()
	c.Rate = 0
	c.Retries = 3

	_, err := c.Get(context.Background(), srv.URL)
	if err == nil {
		t.Error("expected error on 404")
	}
	if hits != 1 {
		t.Errorf("server saw %d hits, want 1 (no retry on 404)", hits)
	}
}

func TestGetStandings(t *testing.T) {
	payload := makeResultSet("Standings",
		[]string{"TeamID", "TeamCity", "TeamName", "Conference", "Division", "WINS", "LOSSES", "WinPCT"},
		[][]interface{}{
			{float64(1610612738), "Boston", "Celtics", "East", "Atlantic", float64(64), float64(18), float64(0.78)},
			{float64(1610612744), "Golden State", "Warriors", "West", "Pacific", float64(46), float64(36), float64(0.561)},
		},
	)
	body, _ := json.Marshal(payload)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write(body)
	}))
	defer srv.Close()

	// We can't inject a custom URL into the client methods directly,
	// so verify the response parsing logic via Get + JSON decoding.
	c := nba.NewClient()
	c.Rate = 0
	c.HTTP = &http.Client{
		Transport: &rewriteTransport{target: srv.URL},
		Timeout:   5 * time.Second,
	}

	standings, err := c.GetStandings(context.Background(), "2023-24")
	if err != nil {
		t.Fatalf("GetStandings: %v", err)
	}
	if len(standings) != 2 {
		t.Fatalf("got %d standings, want 2", len(standings))
	}
	if standings[0].TeamID != 1610612738 {
		t.Errorf("TeamID = %d, want 1610612738", standings[0].TeamID)
	}
	if standings[0].City != "Boston" {
		t.Errorf("City = %q, want Boston", standings[0].City)
	}
	if standings[0].Wins != 64 {
		t.Errorf("Wins = %d, want 64", standings[0].Wins)
	}
}

func TestGetTeamStats(t *testing.T) {
	payload := makeResultSet("LeagueDashTeamStats",
		[]string{"TEAM_ID", "TEAM_NAME", "GP", "W", "L", "W_PCT", "MIN", "PTS", "REB", "AST"},
		[][]interface{}{
			{float64(1610612738), "Boston Celtics", float64(82), float64(64), float64(18), float64(0.78), float64(240.0), float64(120.6), float64(47.1), float64(27.3)},
		},
	)
	body, _ := json.Marshal(payload)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write(body)
	}))
	defer srv.Close()

	c := nba.NewClient()
	c.Rate = 0
	c.HTTP = &http.Client{
		Transport: &rewriteTransport{target: srv.URL},
		Timeout:   5 * time.Second,
	}

	teams, err := c.GetTeamStats(context.Background(), "2023-24", 0)
	if err != nil {
		t.Fatalf("GetTeamStats: %v", err)
	}
	if len(teams) != 1 {
		t.Fatalf("got %d teams, want 1", len(teams))
	}
	if teams[0].Name != "Boston Celtics" {
		t.Errorf("Name = %q, want Boston Celtics", teams[0].Name)
	}
	if teams[0].GP != 82 {
		t.Errorf("GP = %d, want 82", teams[0].GP)
	}
}

func TestGetScoreboard(t *testing.T) {
	payload := makeResultSet("GameHeader",
		[]string{"GAME_DATE_EST", "GAME_SEQUENCE", "GAME_ID", "GAME_STATUS_ID", "GAME_STATUS_TEXT", "GAMECODE", "HOME_TEAM_ID", "VISITOR_TEAM_ID", "SEASON"},
		[][]interface{}{
			{"2024-04-01T00:00:00", float64(1), "0022301100", float64(3), "Final", "20240401/BOSCLE", float64(1610612739), float64(1610612738), "2023"},
		},
	)
	body, _ := json.Marshal(payload)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write(body)
	}))
	defer srv.Close()

	c := nba.NewClient()
	c.Rate = 0
	c.HTTP = &http.Client{
		Transport: &rewriteTransport{target: srv.URL},
		Timeout:   5 * time.Second,
	}

	games, err := c.GetScoreboard(context.Background(), "2024-04-01")
	if err != nil {
		t.Fatalf("GetScoreboard: %v", err)
	}
	if len(games) != 1 {
		t.Fatalf("got %d games, want 1", len(games))
	}
	if games[0].GameID != "0022301100" {
		t.Errorf("GameID = %q, want 0022301100", games[0].GameID)
	}
	if games[0].HomeTeamID != 1610612739 {
		t.Errorf("HomeTeamID = %d, want 1610612739", games[0].HomeTeamID)
	}
	if games[0].StatusText != "Final" {
		t.Errorf("StatusText = %q, want Final", games[0].StatusText)
	}
}

func TestGetRoster(t *testing.T) {
	payload := makeResultSet("CommonTeamRoster",
		[]string{"TeamID", "SEASON", "LeagueID", "PLAYER", "NICKNAME", "NUM", "POSITION", "HEIGHT", "WEIGHT", "BIRTH_DATE"},
		[][]interface{}{
			{float64(1610612738), "2023-24", "00", "Jayson Tatum", "", "0", "F", "6-8", "210", "1998-03-03"},
		},
	)
	body, _ := json.Marshal(payload)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write(body)
	}))
	defer srv.Close()

	c := nba.NewClient()
	c.Rate = 0
	c.HTTP = &http.Client{
		Transport: &rewriteTransport{target: srv.URL},
		Timeout:   5 * time.Second,
	}

	players, err := c.GetRoster(context.Background(), 1610612738, "2023-24")
	if err != nil {
		t.Fatalf("GetRoster: %v", err)
	}
	if len(players) != 1 {
		t.Fatalf("got %d players, want 1", len(players))
	}
	if players[0].Name != "Jayson Tatum" {
		t.Errorf("Name = %q, want Jayson Tatum", players[0].Name)
	}
	if players[0].Number != "0" {
		t.Errorf("Number = %q, want 0", players[0].Number)
	}
	if players[0].Position != "F" {
		t.Errorf("Position = %q, want F", players[0].Position)
	}
}

func TestGetTeamStatsLimit(t *testing.T) {
	rows := [][]interface{}{
		{float64(1), "Team A", float64(82), float64(50), float64(32), float64(0.61), float64(240.0), float64(110.0), float64(45.0), float64(25.0)},
		{float64(2), "Team B", float64(82), float64(48), float64(34), float64(0.585), float64(240.0), float64(108.0), float64(44.0), float64(24.0)},
		{float64(3), "Team C", float64(82), float64(45), float64(37), float64(0.549), float64(240.0), float64(107.0), float64(43.0), float64(23.0)},
	}
	payload := makeResultSet("LeagueDashTeamStats",
		[]string{"TEAM_ID", "TEAM_NAME", "GP", "W", "L", "W_PCT", "MIN", "PTS", "REB", "AST"},
		rows,
	)
	body, _ := json.Marshal(payload)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write(body)
	}))
	defer srv.Close()

	c := nba.NewClient()
	c.Rate = 0
	c.HTTP = &http.Client{
		Transport: &rewriteTransport{target: srv.URL},
		Timeout:   5 * time.Second,
	}

	teams, err := c.GetTeamStats(context.Background(), "2023-24", 2)
	if err != nil {
		t.Fatalf("GetTeamStats with limit: %v", err)
	}
	if len(teams) != 2 {
		t.Errorf("got %d teams with limit=2, want 2", len(teams))
	}
}

// rewriteTransport redirects all requests to a fixed target URL (test server).
type rewriteTransport struct {
	target string
}

func (t *rewriteTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	parsed := *req.URL
	parsed.Scheme = "http"
	// Strip "http://" prefix to get just the host:port of the test server.
	host := t.target
	if len(host) > 7 {
		host = host[7:]
	}
	parsed.Host = host
	req2 := req.Clone(req.Context())
	req2.URL = &parsed
	return http.DefaultTransport.RoundTrip(req2)
}
