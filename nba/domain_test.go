package nba

import (
	"testing"
)

// domain_test.go covers the URI driver's pure string functions and
// host wiring. No network is used here.

func TestDomainInfo(t *testing.T) {
	info := Domain{}.Info()
	if info.Scheme != "nba" {
		t.Errorf("Scheme = %q, want nba", info.Scheme)
	}
	if len(info.Hosts) == 0 || info.Hosts[0] != Host {
		t.Errorf("Hosts = %v, want [%s]", info.Hosts, Host)
	}
	if info.Identity.Binary != "nba" {
		t.Errorf("Identity.Binary = %q, want nba", info.Identity.Binary)
	}
}

func TestClassifyTeamID(t *testing.T) {
	typ, id, err := Domain{}.Classify("1610612738")
	if err != nil {
		t.Fatalf("Classify: %v", err)
	}
	if typ != "team" || id != "1610612738" {
		t.Errorf("Classify(teamID) = (%q, %q), want (team, 1610612738)", typ, id)
	}
}

func TestClassifyDate(t *testing.T) {
	typ, id, err := Domain{}.Classify("2024-04-01")
	if err != nil {
		t.Fatalf("Classify: %v", err)
	}
	if typ != "date" || id != "2024-04-01" {
		t.Errorf("Classify(date) = (%q, %q), want (date, 2024-04-01)", typ, id)
	}
}

func TestClassifyGenericTeam(t *testing.T) {
	typ, id, err := Domain{}.Classify("boston")
	if err != nil {
		t.Fatalf("Classify: %v", err)
	}
	if typ != "team" {
		t.Errorf("Classify(generic) type = %q, want team", typ)
	}
	if id != "boston" {
		t.Errorf("Classify(generic) id = %q, want boston", id)
	}
}

func TestClassifyEmpty(t *testing.T) {
	_, _, err := Domain{}.Classify("")
	if err == nil {
		t.Error("Classify(\"\") should return error")
	}
}

func TestLocateTeam(t *testing.T) {
	got, err := Domain{}.Locate("team", "1610612738")
	want := "https://www.nba.com/team/1610612738"
	if err != nil || got != want {
		t.Errorf("Locate(team) = (%q, %v), want (%q, nil)", got, err, want)
	}
}

func TestLocateDate(t *testing.T) {
	got, err := Domain{}.Locate("date", "0022400123")
	want := "https://www.nba.com/game/0022400123"
	if err != nil || got != want {
		t.Errorf("Locate(date) = (%q, %v), want (%q, nil)", got, err, want)
	}
}

func TestLocateUnknownType(t *testing.T) {
	_, err := Domain{}.Locate("bogus", "123")
	if err == nil {
		t.Error("Locate(bogus) should return error")
	}
}

func TestRowToMap(t *testing.T) {
	headers := []string{"TEAM_ID", "TEAM_NAME", "GP"}
	row := []interface{}{float64(1610612738), "Boston Celtics", float64(82)}
	m := rowToMap(headers, row)
	if asInt(m["TEAM_ID"]) != 1610612738 {
		t.Errorf("TEAM_ID = %v, want 1610612738", m["TEAM_ID"])
	}
	if asStr(m["TEAM_NAME"]) != "Boston Celtics" {
		t.Errorf("TEAM_NAME = %v, want Boston Celtics", m["TEAM_NAME"])
	}
	if asInt(m["GP"]) != 82 {
		t.Errorf("GP = %v, want 82", m["GP"])
	}
}

func TestFindResultSet(t *testing.T) {
	rs := nbaResultSets{}
	rs.ResultSets = []struct {
		Name    string          `json:"name"`
		Headers []string        `json:"headers"`
		RowSet  [][]interface{} `json:"rowSet"`
	}{
		{Name: "Standings", Headers: []string{"TeamID", "WINS"}, RowSet: [][]interface{}{{float64(1), float64(50)}}},
	}
	headers, rows, err := findResultSet(rs, "Standings")
	if err != nil {
		t.Fatalf("findResultSet: %v", err)
	}
	if len(headers) != 2 {
		t.Errorf("headers len = %d, want 2", len(headers))
	}
	if len(rows) != 1 {
		t.Errorf("rows len = %d, want 1", len(rows))
	}
}

func TestFindResultSetMissing(t *testing.T) {
	rs := nbaResultSets{}
	_, _, err := findResultSet(rs, "NoSuchSet")
	if err == nil {
		t.Error("findResultSet should return error for missing set")
	}
}

func TestAsHelpers(t *testing.T) {
	if asInt(float64(42)) != 42 {
		t.Error("asInt(float64(42)) != 42")
	}
	if asFloat(float64(3.14)) != 3.14 {
		t.Error("asFloat mismatch")
	}
	if asStr("hello") != "hello" {
		t.Error("asStr mismatch")
	}
	if asInt(nil) != 0 {
		t.Error("asInt(nil) != 0")
	}
	if asFloat(nil) != 0 {
		t.Error("asFloat(nil) != 0")
	}
	if asStr(nil) != "" {
		t.Error("asStr(nil) != empty")
	}
}
