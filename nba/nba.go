// Package nba is the library behind the nba command line:
// the HTTP client, request shaping, and the typed data models for
// stats.nba.com.
//
// The NBA Stats API requires specific HTTP headers on every request or it
// returns 403. This client sets all required headers automatically.
package nba

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Host is the NBA Stats API host.
const Host = "stats.nba.com"

// BaseURL is the root every request is built from.
const BaseURL = "https://" + Host

// Client talks to stats.nba.com over HTTP.
type Client struct {
	HTTP    *http.Client
	Rate    time.Duration
	Retries int

	last time.Time
}

// NewClient returns a Client with sensible defaults: a 30s timeout, a 500ms
// minimum gap between requests, and three retries on transient errors.
func NewClient() *Client {
	return &Client{
		HTTP:    &http.Client{Timeout: 30 * time.Second},
		Rate:    500 * time.Millisecond,
		Retries: 3,
	}
}

// Get fetches url and returns the response body. It paces and retries
// according to the client settings.
func (c *Client) Get(ctx context.Context, url string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt <= c.Retries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff(attempt)):
			}
		}
		body, retry, err := c.do(ctx, url)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if !retry {
			return nil, err
		}
	}
	return nil, fmt.Errorf("get %s: %w", url, lastErr)
}

func (c *Client) do(ctx context.Context, url string) (body []byte, retry bool, err error) {
	c.pace()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, false, err
	}
	// The NBA Stats API requires these exact headers or returns 403.
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36")
	req.Header.Set("Referer", "https://www.nba.com")
	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	req.Header.Set("Origin", "https://www.nba.com")

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, true, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return nil, true, fmt.Errorf("http %d", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("http %d", resp.StatusCode)
	}

	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, true, err
	}
	return b, false, nil
}

// pace blocks until at least Rate has passed since the previous request.
func (c *Client) pace() {
	if c.Rate <= 0 {
		return
	}
	if wait := c.Rate - time.Since(c.last); wait > 0 {
		time.Sleep(wait)
	}
	c.last = time.Now()
}

func backoff(attempt int) time.Duration {
	d := time.Duration(attempt) * 500 * time.Millisecond
	if d > 5*time.Second {
		d = 5 * time.Second
	}
	return d
}

// --- NBA API response types ---

// nbaResultSets is the envelope all NBA Stats API responses share.
type nbaResultSets struct {
	ResultSets []struct {
		Name    string          `json:"name"`
		Headers []string        `json:"headers"`
		RowSet  [][]interface{} `json:"rowSet"`
	} `json:"resultSets"`
}

// findResultSet finds a named result set in an nbaResultSets response.
func findResultSet(rs nbaResultSets, name string) (headers []string, rows [][]interface{}, err error) {
	for _, s := range rs.ResultSets {
		if s.Name == name {
			return s.Headers, s.RowSet, nil
		}
	}
	return nil, nil, fmt.Errorf("result set %q not found", name)
}

// rowToMap converts a row and its headers into a map for easy field access.
func rowToMap(headers []string, row []interface{}) map[string]interface{} {
	m := make(map[string]interface{}, len(headers))
	for i, h := range headers {
		if i < len(row) {
			m[h] = row[i]
		}
	}
	return m
}

// decodeResultSets parses the raw JSON body into nbaResultSets.
func decodeResultSets(body []byte) (nbaResultSets, error) {
	var rs nbaResultSets
	if err := json.Unmarshal(body, &rs); err != nil {
		return rs, fmt.Errorf("decode nba response: %w", err)
	}
	return rs, nil
}

// asInt converts an interface{} value to int (NBA API returns numbers as float64).
func asInt(v interface{}) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	}
	return 0
}

// asFloat converts an interface{} value to float64.
func asFloat(v interface{}) float64 {
	if n, ok := v.(float64); ok {
		return n
	}
	return 0
}

// asStr converts an interface{} value to string.
func asStr(v interface{}) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

// --- Output types ---

// Standing is one team's season standing.
type Standing struct {
	TeamID     int     `kit:"id" json:"team_id"`
	City       string  `json:"city"`
	Name       string  `json:"name"`
	Conference string  `json:"conference"`
	Division   string  `json:"division"`
	Wins       int     `json:"wins"`
	Losses     int     `json:"losses"`
	WinPct     float64 `json:"win_pct"`
}

// TeamStats holds per-game averages for one team in a season.
type TeamStats struct {
	TeamID  int     `kit:"id" json:"team_id"`
	Name    string  `json:"name"`
	GP      int     `json:"games_played"`
	Wins    int     `json:"wins"`
	Losses  int     `json:"losses"`
	PTS     float64 `json:"pts_per_game"`
	REB     float64 `json:"reb_per_game"`
	AST     float64 `json:"ast_per_game"`
}

// Game is one game from the scoreboard.
type Game struct {
	GameID     string `kit:"id" json:"game_id"`
	Date       string `json:"date"`
	HomeTeamID int    `json:"home_team_id"`
	AwayTeamID int    `json:"away_team_id"`
	StatusText string `json:"status"`
	Season     string `json:"season"`
}

// RosterPlayer is one player entry on a team roster.
type RosterPlayer struct {
	TeamID   int    `kit:"id" json:"team_id"`
	Name     string `json:"name"`
	Number   string `json:"number"`
	Position string `json:"position"`
	Height   string `json:"height"`
	Weight   string `json:"weight"`
}

// --- Client methods ---

// GetStandings fetches league standings for the given season.
func (c *Client) GetStandings(ctx context.Context, season string) ([]*Standing, error) {
	url := BaseURL + "/stats/leaguestandings?LeagueID=00&Season=" + season + "&SeasonType=Regular+Season"
	body, err := c.Get(ctx, url)
	if err != nil {
		return nil, err
	}
	rs, err := decodeResultSets(body)
	if err != nil {
		return nil, err
	}
	headers, rows, err := findResultSet(rs, "Standings")
	if err != nil {
		return nil, err
	}
	var out []*Standing
	for _, row := range rows {
		m := rowToMap(headers, row)
		out = append(out, &Standing{
			TeamID:     asInt(m["TeamID"]),
			City:       asStr(m["TeamCity"]),
			Name:       asStr(m["TeamName"]),
			Conference: asStr(m["Conference"]),
			Division:   asStr(m["Division"]),
			Wins:       asInt(m["WINS"]),
			Losses:     asInt(m["LOSSES"]),
			WinPct:     asFloat(m["WinPCT"]),
		})
	}
	return out, nil
}

// GetTeamStats fetches per-game team stats for the given season.
func (c *Client) GetTeamStats(ctx context.Context, season string, limit int) ([]*TeamStats, error) {
	url := BaseURL + "/stats/leaguedashteamstats?" +
		"Conference=&DateFrom=&DateTo=&Division=&GameScope=&GameSegment=" +
		"&LastNGames=0&LeagueID=00&Location=&MeasureType=Base&Month=0" +
		"&OpponentTeamID=0&Outcome=&PORound=0&PaceAdjust=N&PerMode=PerGame" +
		"&Period=0&PlayerExperience=&PlayerPosition=&PlusMinus=N&Rank=N" +
		"&Season=" + season +
		"&SeasonSegment=&SeasonType=Regular+Season&ShotClockRange=" +
		"&StarterBench=&TeamID=0&TwoWay=0&VsConference=&VsDivision="
	body, err := c.Get(ctx, url)
	if err != nil {
		return nil, err
	}
	rs, err := decodeResultSets(body)
	if err != nil {
		return nil, err
	}
	headers, rows, err := findResultSet(rs, "LeagueDashTeamStats")
	if err != nil {
		return nil, err
	}
	var out []*TeamStats
	for _, row := range rows {
		m := rowToMap(headers, row)
		out = append(out, &TeamStats{
			TeamID:  asInt(m["TEAM_ID"]),
			Name:    asStr(m["TEAM_NAME"]),
			GP:      asInt(m["GP"]),
			Wins:    asInt(m["W"]),
			Losses:  asInt(m["L"]),
			PTS:     asFloat(m["PTS"]),
			REB:     asFloat(m["REB"]),
			AST:     asFloat(m["AST"]),
		})
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out, nil
}

// GetScoreboard fetches the game scoreboard for a given date (YYYY-MM-DD).
func (c *Client) GetScoreboard(ctx context.Context, date string) ([]*Game, error) {
	url := BaseURL + "/stats/scoreboardv2?DayOffset=0&GameDate=" + date + "&LeagueID=00"
	body, err := c.Get(ctx, url)
	if err != nil {
		return nil, err
	}
	rs, err := decodeResultSets(body)
	if err != nil {
		return nil, err
	}
	headers, rows, err := findResultSet(rs, "GameHeader")
	if err != nil {
		return nil, err
	}
	var out []*Game
	for _, row := range rows {
		m := rowToMap(headers, row)
		out = append(out, &Game{
			GameID:     asStr(m["GAME_ID"]),
			Date:       asStr(m["GAME_DATE_EST"]),
			HomeTeamID: asInt(m["HOME_TEAM_ID"]),
			AwayTeamID: asInt(m["VISITOR_TEAM_ID"]),
			StatusText: asStr(m["GAME_STATUS_TEXT"]),
			Season:     asStr(m["SEASON"]),
		})
	}
	return out, nil
}

// GetRoster fetches the roster for a team in a given season.
func (c *Client) GetRoster(ctx context.Context, teamID int, season string) ([]*RosterPlayer, error) {
	url := fmt.Sprintf("%s/stats/commonteamroster?TeamID=%d&Season=%s", BaseURL, teamID, season)
	body, err := c.Get(ctx, url)
	if err != nil {
		return nil, err
	}
	rs, err := decodeResultSets(body)
	if err != nil {
		return nil, err
	}
	headers, rows, err := findResultSet(rs, "CommonTeamRoster")
	if err != nil {
		return nil, err
	}
	var out []*RosterPlayer
	for _, row := range rows {
		m := rowToMap(headers, row)
		out = append(out, &RosterPlayer{
			TeamID:   asInt(m["TeamID"]),
			Name:     asStr(m["PLAYER"]),
			Number:   asStr(m["NUM"]),
			Position: asStr(m["POSITION"]),
			Height:   asStr(m["HEIGHT"]),
			Weight:   asStr(m["WEIGHT"]),
		})
	}
	return out, nil
}
