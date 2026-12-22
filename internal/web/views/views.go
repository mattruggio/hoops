// Package views holds the pages, as templ components.
package views

import (
	_ "embed"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mattruggio/hoops/internal/stats"
	"github.com/mattruggio/hoops/internal/store"
)

const (
	UsernamePattern = `[A-Za-z0-9]+(-[A-Za-z0-9]+)*`
	UsernameMax     = 30
)

type Assets struct {
	Stylesheet string
	Entry      string
	ImportMap  string
	Preloads   []string
}

type Flash struct {
	Notice string `json:",omitempty"`
	Alert  string `json:",omitempty"`
}

type Page struct {
	Title    string
	Nav      string // the active navigation item
	PlayerID int64  // preselected by the Log shots button
	User     *store.User
	Assets   Assets
	Flash    Flash
}

// Errors maps form field names to what is wrong with them.
type Errors map[string]string

type SignupForm struct {
	Username, TimeZone string
	Errors             Errors
}

type LoginForm struct {
	Username, Error string
}

type AccountForm struct {
	Username, TimeZone string
	Errors             Errors
}

// ShotForm holds what was typed, so an invalid form comes back unchanged.
type ShotForm struct {
	ID                                    int64 // 0 for a new entry
	PlayerID, Date, Time, Attempts, Makes string
	TimeZone                              string
	Players                               []store.Player
	Errors                                Errors
}

type ShotList struct {
	Player   *store.Player // nil for all players
	Shots    []store.ShotLog
	Location *time.Location
	Page     int
	More     bool
}

type DashboardData struct {
	Players  []store.Player
	Player   *store.Player // nil for all players
	Summary  stats.Summary
	ByPlayer map[int64]stats.Totals
	Recent   []store.ShotLog
	Goal     *stats.Goal // one player's next milestone, nil without entries
	Location *time.Location
}

type Board struct {
	Leaders []store.Leader
	Board   store.LeaderBoard
	Range   stats.Range
	UserID  int64 // 0 for visitors
}

func PlayerPath(id int64) string { return fmt.Sprintf("/players/%d", id) }

func playerPhotoPath(id int64, version string) string {
	return fmt.Sprintf("/avatars/players/%d?v=%s", id, version)
}

func dashboardPath(p *store.Player, r stats.Range) string {
	path := "/"
	if p != nil {
		path = PlayerPath(p.ID)
	}
	if r != stats.Month {
		path += "?range=" + string(r)
	}
	return path
}

func newShotPath(playerID int64) string {
	if playerID == 0 {
		return "/shots/new"
	}
	return fmt.Sprintf("/shots/new?player=%d", playerID)
}

func (l ShotList) path(page int) string {
	q := url.Values{}
	if l.Player != nil {
		q.Set("player", strconv.FormatInt(l.Player.ID, 10))
	}
	if page > 1 {
		q.Set("page", strconv.Itoa(page))
	}
	if len(q) == 0 {
		return "/shots"
	}
	return "/shots?" + q.Encode()
}

func (b Board) path(board store.LeaderBoard, r stats.Range) string {
	return fmt.Sprintf("/leaderboard?board=%s&range=%s", board, r)
}

func rangeName(r stats.Range) string {
	switch r {
	case stats.Week:
		return "7 days"
	case stats.Quarter:
		return "90 days"
	case stats.AllTime:
		return "All time"
	}
	return "30 days"
}

func percent(p stats.Pair) string { return fmt.Sprintf("%.1f%%", p.Percent()) }

// entryPercent is an entry's percentage, or "" unless it logged both numbers.
func entryPercent(l store.ShotLog) string {
	if l.Attempts == nil || l.Makes == nil {
		return ""
	}
	return percent(stats.Pair{Attempts: *l.Attempts, Makes: *l.Makes})
}

// Counts says what an entry logged, such as "21 made, 50 taken".
func Counts(l store.ShotLog) string {
	var parts []string
	if l.Makes != nil {
		parts = append(parts, commas(*l.Makes)+" made")
	}
	if l.Attempts != nil {
		parts = append(parts, commas(*l.Attempts)+" taken")
	}
	return strings.Join(parts, ", ")
}

// Cheer celebrates the best thing about a new entry.
func Cheer(f stats.Feats) string {
	switch {
	case f.Milestone > 0:
		return fmt.Sprintf("That's %s shots %s all time!", commas(f.Milestone), f.Kind)
	case f.BestDay > 0:
		return fmt.Sprintf("New personal best: %s %s in a day!", commas(f.BestDay), f.Kind)
	case f.First:
		return "First one in the books. Now build on it."
	case f.Streak > 1:
		return fmt.Sprintf("That's %d days in a row. Keep it going!", f.Streak)
	}
	return "Every rep counts."
}

// commas writes 12345 as 12,345.
func commas(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return commas(n) + " " + word + "s"
}

// change compares a total with the period before it.
type change struct {
	Text, Class string
}

func newChange(diff float64, text string) change {
	switch {
	case diff > 0:
		return change{"▲ " + text, "up"}
	case diff < 0:
		return change{"▼ " + text, "down"}
	}
	return change{"No change", ""}
}

func countChange(now, before int) change {
	return newChange(float64(now-before), commas(max(now-before, before-now)))
}

func percentChange(now, before stats.Pair) change {
	diff := now.Percent() - before.Percent()
	if diff > -0.05 && diff < 0.05 {
		diff = 0
	}
	return newChange(diff, fmt.Sprintf("%.1f pts", max(diff, -diff)))
}

func initial(s string) string {
	for _, r := range s {
		return strings.ToUpper(string(r))
	}
	return ""
}

func day(t time.Time, loc *time.Location) string { return t.In(loc).Format("Mon, Jan 2, 2006") }

func clock(t time.Time, loc *time.Location) string { return t.In(loc).Format("3:04 PM") }

//go:embed zones.txt
var zoneFile string

type zoneGroup struct {
	Name  string
	Zones []string
}

// zoneGroups lists the time zones to choose from. The user's own is added if
// it is missing, as browsers may report an older name for one.
func zoneGroups(selected string) []zoneGroup {
	common := []string{
		"America/New_York", "America/Chicago", "America/Denver", "America/Phoenix",
		"America/Los_Angeles", "America/Anchorage", "Pacific/Honolulu",
	}
	var rest []string
	for _, z := range append(strings.Fields(zoneFile), "UTC") {
		if !slices.Contains(common, z) {
			rest = append(rest, z)
		}
	}
	if selected != "" && !slices.Contains(common, selected) && !slices.Contains(rest, selected) {
		rest = append(rest, selected)
	}
	slices.Sort(rest)
	return []zoneGroup{{"United States", common}, {"Everywhere", rest}}
}

func zoneName(z string) string { return strings.ReplaceAll(z, "_", " ") }
