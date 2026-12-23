package stats

import (
	"time"

	"github.com/mattruggio/hoops/internal/store"
)

var milestones = []int{100, 250, 500, 1_000, 2_500, 5_000, 10_000, 25_000, 50_000, 100_000}

// nextMilestone is the first one above n. Past the list they come every
// 100,000.
func nextMilestone(n int) int {
	for _, m := range milestones {
		if n < m {
			return m
		}
	}
	const step = 100_000
	return (n/step + 1) * step
}

// Goal is a player's next all-time milestone for shots made.
type Goal struct {
	N      int
	Target int
	Badge  string // what reaching it earns, empty past the last badge
}

// NextGoal returns nil until the player has logged shots made.
func NextGoal(allTime Totals) *Goal {
	if !allTime.Made.Logged {
		return nil
	}
	g := &Goal{N: allTime.Made.N, Target: nextMilestone(allTime.Made.N)}
	for _, b := range newBadgeFamilies()["made"].Badges {
		if b.Target == g.Target {
			g.Badge = b.Name
		}
	}
	return g
}

// Feats is what a new entry achieved. Zero values mean it did not.
type Feats struct {
	Badges  []EarnedBadge
	BestDay int // new record for shots made in one day
	Streak  int // days in a row, on the first entry of today
}

// FeatsOf compares an entry just added with the rest of the player's
// history, which includes it.
func FeatsOf(shots []store.ShotLog, added store.ShotLog, now time.Time) Feats {
	f := Feats{Badges: newBadges(shots, added, now)}
	h := history{days: byDay(shots, now), today: calendarDay(now)}
	day := calendarDay(added.TakenAt.In(now.Location()))
	if day.Equal(h.today) && h.days[day] == TotalsOf(added) {
		f.Streak = h.streak()
	}

	if added.Makes == nil {
		return f
	}
	best, others := 0, false
	for d, t := range h.days {
		if t.Made.Logged && !d.Equal(day) {
			best, others = max(best, t.Made.N), true
		}
	}
	if n := h.days[day].Made.N; others && n > best {
		f.BestDay = n
	}
	return f
}
