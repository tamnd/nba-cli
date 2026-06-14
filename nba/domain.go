package nba

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/tamnd/any-cli/kit"
	"github.com/tamnd/any-cli/kit/errs"
)

// domain.go exposes nba as a kit Domain: a driver that a multi-domain
// host (ant) enables with a single blank import,
//
//	import _ "github.com/tamnd/nba-cli/nba"
//
// exactly as a database/sql program enables a driver. The init below registers
// it; the host then dereferences nba:// URIs by routing to the operations
// Register installs. The same Domain also builds the standalone nba binary.
func init() { kit.Register(Domain{}) }

// Domain is the nba driver.
type Domain struct{}

// Info describes the scheme, the hostnames a pasted link is matched against,
// and the identity reused for the binary's help and version.
func (Domain) Info() kit.DomainInfo {
	return kit.DomainInfo{
		Scheme: "nba",
		Hosts:  []string{Host},
		Identity: kit.Identity{
			Binary: "nba",
			Short:  "A command line for NBA stats.",
			Long: `A command line for NBA stats.

nba reads public NBA Stats API data over plain HTTPS, shapes it into
clean records, and prints output that pipes into the rest of your tools. No API
key required.`,
			Site: "www.nba.com",
			Repo: "https://github.com/tamnd/nba-cli",
		},
	}
}

// Register installs the client factory and every operation onto app.
func (Domain) Register(app *kit.App) {
	app.SetClient(newClient)

	// standings: league standings for a season
	kit.Handle(app, kit.OpMeta{
		Name: "standings", Group: "read", List: true,
		Summary:  "Fetch league standings for a season",
		URIType:  "team",
		Args:     []kit.Arg{},
	}, standingsOp)

	// teams: per-game team stats for a season
	kit.Handle(app, kit.OpMeta{
		Name: "teams", Group: "read", List: true,
		Summary: "Fetch per-game team stats for a season",
		URIType: "team",
		Args:    []kit.Arg{},
	}, teamsOp)

	// scoreboard: games for a given date
	kit.Handle(app, kit.OpMeta{
		Name: "scoreboard", Group: "read", List: true,
		Summary: "Fetch game scoreboard for a date",
		URIType: "date",
		Args:    []kit.Arg{{Name: "date", Help: "date YYYY-MM-DD"}},
	}, scoreboardOp)

	// roster: players on a team for a season
	kit.Handle(app, kit.OpMeta{
		Name: "roster", Group: "read", List: true,
		Summary: "Fetch team roster",
		URIType: "team",
		Args:    []kit.Arg{{Name: "team_id", Help: "team ID (e.g. 1610612738 for Boston)"}},
	}, rosterOp)
}

// newClient builds the client from the host-resolved config.
func newClient(_ context.Context, cfg kit.Config) (any, error) {
	c := NewClient()
	if cfg.Rate > 0 {
		c.Rate = cfg.Rate
	}
	if cfg.Retries > 0 {
		c.Retries = cfg.Retries
	}
	if cfg.Timeout > 0 {
		c.HTTP.Timeout = cfg.Timeout
	}
	return c, nil
}

// --- inputs ---

type standingsInput struct {
	Season string  `kit:"flag" help:"season e.g. 2023-24" default:"2023-24"`
	Client *Client `kit:"inject"`
}

type teamsInput struct {
	Season string  `kit:"flag" help:"season e.g. 2023-24" default:"2023-24"`
	Limit  int     `kit:"flag,inherit"`
	Client *Client `kit:"inject"`
}

type scoreboardInput struct {
	Date   string  `kit:"arg" help:"date YYYY-MM-DD"`
	Client *Client `kit:"inject"`
}

type rosterInput struct {
	TeamID int     `kit:"arg" help:"team ID (e.g. 1610612738 for Boston)"`
	Season string  `kit:"flag" help:"season e.g. 2023-24" default:"2023-24"`
	Client *Client `kit:"inject"`
}

// --- handlers ---

func standingsOp(ctx context.Context, in standingsInput, emit func(*Standing) error) error {
	standings, err := in.Client.GetStandings(ctx, in.Season)
	if err != nil {
		return mapErr(err)
	}
	for _, s := range standings {
		if err := emit(s); err != nil {
			return err
		}
	}
	return nil
}

func teamsOp(ctx context.Context, in teamsInput, emit func(*TeamStats) error) error {
	teams, err := in.Client.GetTeamStats(ctx, in.Season, in.Limit)
	if err != nil {
		return mapErr(err)
	}
	for _, t := range teams {
		if err := emit(t); err != nil {
			return err
		}
	}
	return nil
}

func scoreboardOp(ctx context.Context, in scoreboardInput, emit func(*Game) error) error {
	games, err := in.Client.GetScoreboard(ctx, in.Date)
	if err != nil {
		return mapErr(err)
	}
	for _, g := range games {
		if err := emit(g); err != nil {
			return err
		}
	}
	return nil
}

func rosterOp(ctx context.Context, in rosterInput, emit func(*RosterPlayer) error) error {
	players, err := in.Client.GetRoster(ctx, in.TeamID, in.Season)
	if err != nil {
		return mapErr(err)
	}
	for _, p := range players {
		if err := emit(p); err != nil {
			return err
		}
	}
	return nil
}

// --- Resolver: URI driver string functions, pure and network-free ---

var (
	teamIDRE = regexp.MustCompile(`^\d{10}$`)
	dateRE   = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
)

// Classify turns any accepted input into the canonical (type, id).
func (Domain) Classify(input string) (uriType, id string, err error) {
	input = strings.TrimSpace(input)
	if teamIDRE.MatchString(input) {
		return "team", input, nil
	}
	if dateRE.MatchString(input) {
		return "date", input, nil
	}
	// default: treat as team reference
	if input != "" {
		return "team", input, nil
	}
	return "", "", errs.Usage("unrecognized nba reference: %q", input)
}

// Locate is the inverse: the live https URL for a (type, id).
func (Domain) Locate(uriType, id string) (string, error) {
	switch uriType {
	case "team":
		return fmt.Sprintf("https://www.nba.com/team/%s", id), nil
	case "date":
		return fmt.Sprintf("https://www.nba.com/game/%s", id), nil
	default:
		return "", errs.Usage("nba has no resource type %q", uriType)
	}
}

// mapErr converts a library error into the kit error kind.
func mapErr(err error) error {
	return err
}
