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
	// NamePattern and NameMax are the rule for usernames and player names.
	// Browsers run the pattern too, and need the hyphen escaped.
	NamePattern = `[A-Za-z0-9]+([_\-][A-Za-z0-9]+)*`
	NameMax     = 30
	// NoteMax is the longest note on an entry, in characters.
	NoteMax = 500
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
	PlayerID int64  // preselected by the Log button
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
	Next            string // where to go after logging in
}

type AccountForm struct {
	Username, TimeZone string
	Errors             Errors
}

// ShotForm holds what was typed, so an invalid form comes back unchanged.
type ShotForm struct {
	ID                                    int64 // 0 for a new entry
	PlayerID, Date, Time, Makes           string
	Pushups, WallSitMin, WallSitSec, Note string
	WorkoutHour, WorkoutMin, WorkoutSec   string
	TimeZone                              string
	Players                               []store.Player
	Errors                                Errors
}

type ShotList struct {
	Player   *store.Player // nil for all players
	ReadOnly bool          // someone else's player
	Days     []stats.Day
	Location *time.Location
	Page     int
	More     bool
}

type DashboardData struct {
	Players  []store.Player
	Player   *store.Player // nil for all players
	Summary  stats.Summary
	ByPlayer map[int64]stats.Totals
	Recent   []stats.Day
	Goal     *stats.Goal         // one player's next milestone, nil without entries
	Badges   []stats.BadgeFamily // the player's, nil for all players
	Location *time.Location
	// Followers is one player's, and Follows is other people's players the
	// user follows or asked to, for the all-players dashboard.
	Followers []store.Follower
	Follows   []store.PlayerCard
	// FollowTotals covers the same range as Summary.
	FollowTotals map[int64]stats.Totals
}

func PlayerPath(id int64) string { return fmt.Sprintf("/players/%d", id) }

func playerPhotoPath(id int64, version string) string {
	return fmt.Sprintf("/avatars/players/%d?v=%s", id, version)
}

// rangePath adds a date range to a dashboard's or player's path.
func rangePath(path string, r stats.Range) string {
	if r == stats.Month {
		return path
	}
	return path + "?range=" + string(r)
}

func dashboardPath(p *store.Player, r stats.Range) string {
	if p == nil {
		return rangePath("/", r)
	}
	return rangePath(PlayerPath(p.ID), r)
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

// Counts says what an entry logged, such as "21 made, 30 push-ups".
func Counts(l store.ShotLog) string {
	var parts []string
	if l.Makes != nil {
		parts = append(parts, commas(*l.Makes)+" made")
	}
	if l.Pushups != nil {
		parts = append(parts, plural(*l.Pushups, "push-up"))
	}
	if n := l.WallSitSeconds; n != nil {
		parts = append(parts, duration(*n)+" wall sit")
	}
	if n := l.WorkoutSeconds; n != nil {
		parts = append(parts, duration(*n)+" workout")
	}
	return strings.Join(parts, ", ")
}

// totalsText adds up a player's numbers in one line, leaving out the ones
// they never logged.
func totalsText(t stats.Totals) string {
	var parts []string
	if t.Made.Logged {
		parts = append(parts, commas(t.Made.N)+" made")
	}
	if t.Pushups.Logged {
		parts = append(parts, plural(t.Pushups.N, "push-up"))
	}
	if t.WallSits.Logged {
		parts = append(parts, duration(t.WallSits.N)+" wall sits")
	}
	if t.WorkoutTime.Logged {
		parts = append(parts, duration(t.WorkoutTime.N)+" workout")
	}
	if len(parts) == 0 {
		return "Nothing logged"
	}
	return strings.Join(parts, " · ")
}

// duration writes seconds as 1:05, or 1:02:05 from an hour up.
func duration(seconds int) string {
	if seconds >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", seconds/3600, seconds/60%60, seconds%60)
	}
	return fmt.Sprintf("%d:%02d", seconds/60, seconds%60)
}

// Cheer celebrates the best thing about a new entry.
func Cheer(f stats.Feats) string {
	switch n := len(f.Badges); {
	case n == 1:
		return "New badge: " + f.Badges[0].Name + "!"
	case n == 2:
		return "New badges: " + f.Badges[0].Name + " and " + f.Badges[1].Name + "!"
	case n > 2:
		return fmt.Sprintf("New badges: %s, %s, and %d more!", f.Badges[0].Name, f.Badges[1].Name, n-2)
	case f.BestDay > 0:
		return fmt.Sprintf("New personal best: %s made in a day!", commas(f.BestDay))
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

func durationChange(now, before int) change {
	return newChange(float64(now-before), duration(max(now-before, before-now)))
}

func initial(s string) string {
	for _, r := range s {
		return strings.ToUpper(string(r))
	}
	return ""
}

const dayFormat = "Mon, Jan 2, 2006"

func day(t time.Time, loc *time.Location) string { return t.In(loc).Format(dayFormat) }

// dayDetail says how many entries a day has, and whose if it may vary.
func dayDetail(d stats.Day, showPlayer bool) string {
	text := fmt.Sprintf("%d entries", len(d.Shots))
	if !showPlayer {
		return text
	}
	var names []string
	for _, l := range d.Shots {
		if !slices.Contains(names, l.PlayerName) {
			names = append(names, l.PlayerName)
		}
	}
	slices.Sort(names)
	return strings.Join(names, ", ") + " · " + text
}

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
