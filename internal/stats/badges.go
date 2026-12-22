package stats

import (
	"maps"
	"slices"
	"time"

	"github.com/mattruggio/hoops/internal/store"
)

// Badge is a reward for reaching a number.
type Badge struct {
	Name   string
	Target int
	Earned time.Time // calendar day as midnight UTC, zero while locked
	New    bool      // earned today
}

// BadgeFamily is a set of badges for the same kind of effort.
type BadgeFamily struct {
	Key    string
	Title  string
	Label  string // what Target counts, as in "100 shots made"
	Value  int    // how far the player has come
	Badges []Badge
}

// EarnedBadge is a badge with the family it belongs to.
type EarnedBadge struct {
	Family BadgeFamily
	Badge
}

// Daily streaks stop at 30 on purpose. Players need rest days, so staying
// consistent for longer is rewarded by the week.
func newBadgeFamilies() map[string]*BadgeFamily {
	return map[string]*BadgeFamily{
		"made": {Title: "Shots made", Label: "shots made", Badges: []Badge{
			{Name: "Century Club", Target: 100}, {Name: "Finding Rhythm", Target: 250}, {Name: "Heating Up", Target: 500},
			{Name: "On Fire", Target: 1_000}, {Name: "Automatic", Target: 2_500}, {Name: "Bucket Getter", Target: 5_000},
			{Name: "Gym Legend", Target: 10_000}, {Name: "Unstoppable", Target: 25_000}, {Name: "Hall of Famer", Target: 50_000},
			{Name: "The GOAT", Target: 100_000},
		}},
		"taken": {Title: "Shots taken", Label: "shots taken", Badges: []Badge{
			{Name: "Getting Loose", Target: 100}, {Name: "Green Light", Target: 250}, {Name: "Volume Shooter", Target: 500},
			{Name: "Thousand Club", Target: 1_000}, {Name: "Worn-Out Net", Target: 2_500}, {Name: "Gym Rat", Target: 5_000},
			{Name: "Ten Thousand Up", Target: 10_000}, {Name: "Keys to the Gym", Target: 25_000}, {Name: "Never Stops", Target: 50_000},
			{Name: "Six Figures", Target: 100_000},
		}},
		"days": {Title: "Days in the gym", Label: "days in the gym", Badges: []Badge{
			{Name: "Day One", Target: 1}, {Name: "Showing Up", Target: 10}, {Name: "Putting In Work", Target: 25},
			{Name: "Second Home", Target: 50}, {Name: "Hundred Strong", Target: 100}, {Name: "Lives in the Gym", Target: 250},
		}},
		"weeks": {Title: "Weekly streaks", Label: "weeks in a row", Badges: []Badge{
			{Name: "Regular", Target: 4}, {Name: "Committed", Target: 8}, {Name: "Off-Season Grind", Target: 12},
			{Name: "Half-Year Hustle", Target: 26}, {Name: "Year-Round", Target: 52},
		}},
		"streak": {Title: "Daily streaks", Label: "days in a row", Badges: []Badge{
			{Name: "Three-Peat", Target: 3}, {Name: "Full Week", Target: 7}, {Name: "Locked In", Target: 14}, {Name: "Iron Will", Target: 30},
		}},
		"bigday": {Title: "Big days", Label: "made in a day", Badges: []Badge{
			{Name: "Good Day", Target: 50}, {Name: "Triple Digits", Target: 100}, {Name: "Big-Time Day", Target: 250}, {Name: "Career Day", Target: 500},
		}},
	}
}

var badgeOrder = []string{"made", "taken", "days", "weeks", "streak", "bigday"}

func (f *BadgeFamily) reach(value int, day time.Time) {
	f.Value = max(f.Value, value)
	for i := range f.Badges {
		if b := &f.Badges[i]; b.Earned.IsZero() && value >= b.Target {
			b.Earned = day
		}
	}
}

// Badges replays a player's history to find what they earned and when.
// Families about a number they never logged are left out. It is nil before
// the first entry.
func Badges(shots []store.ShotLog, now time.Time) []BadgeFamily {
	if len(shots) == 0 {
		return nil
	}
	days := byDay(shots, now)
	f := newBadgeFamilies()
	var all Totals
	var lastDay, lastWeek time.Time
	streak, weeks := 0, 0
	for i, d := range slices.SortedFunc(maps.Keys(days), time.Time.Compare) {
		if d.AddDate(0, 0, -1).Equal(lastDay) {
			streak++
		} else {
			streak = 1
		}
		switch week := ByWeek.start(d); {
		case week.Equal(lastWeek):
		case week.AddDate(0, 0, -7).Equal(lastWeek):
			weeks++
		default:
			weeks = 1
		}
		lastDay, lastWeek = d, ByWeek.start(d)

		all = all.plus(days[d])
		f["made"].reach(all.Made.N, d)
		f["taken"].reach(all.Taken.N, d)
		f["days"].reach(i+1, d)
		f["weeks"].reach(weeks, d)
		f["streak"].reach(streak, d)
		f["bigday"].reach(days[d].Made.N, d)
	}

	today := calendarDay(now)
	var families []BadgeFamily
	for _, key := range badgeOrder {
		if (key == "made" || key == "bigday") && !all.Made.Logged || key == "taken" && !all.Taken.Logged {
			continue
		}
		family := *f[key]
		family.Key = key
		for i := range family.Badges {
			family.Badges[i].New = family.Badges[i].Earned.Equal(today)
		}
		families = append(families, family)
	}
	return families
}

// Earned lists the badges already won, latest first.
func Earned(families []BadgeFamily) []EarnedBadge {
	var earned []EarnedBadge
	for _, f := range families {
		for _, b := range f.Badges {
			if !b.Earned.IsZero() {
				earned = append(earned, EarnedBadge{f, b})
			}
		}
	}
	slices.SortStableFunc(earned, func(a, b EarnedBadge) int { return b.Earned.Compare(a.Earned) })
	return earned
}

// newBadges is what an entry just added earned.
func newBadges(shots []store.ShotLog, added store.ShotLog, now time.Time) []EarnedBadge {
	i := slices.IndexFunc(shots, func(l store.ShotLog) bool {
		return l.TakenAt.Equal(added.TakenAt) && totalsOf(l) == totalsOf(added)
	})
	if i < 0 {
		return nil
	}
	had := map[string]bool{}
	for _, b := range Earned(Badges(slices.Delete(slices.Clone(shots), i, i+1), now)) {
		had[b.Name] = true
	}
	return slices.DeleteFunc(Earned(Badges(shots, now)), func(b EarnedBadge) bool { return had[b.Name] })
}
