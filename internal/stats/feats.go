package stats

import (
	"time"

	"github.com/mattruggio/hoops/internal/store"
)

// Kind is one of the two numbers people log.
type Kind string

const (
	Made  Kind = "made"
	Taken Kind = "taken"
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

// Goal is a player's next all-time milestone.
type Goal struct {
	Kind   Kind
	N      int
	Target int
	Badge  string // what reaching it earns, empty past the last badge
}

// NextGoal follows shots made, or shots taken for players who only log
// those. It returns nil before the first entry.
func NextGoal(allTime Totals) *Goal {
	switch {
	case allTime.Made.Logged:
		return newGoal(Made, allTime.Made.N)
	case allTime.Taken.Logged:
		return newGoal(Taken, allTime.Taken.N)
	}
	return nil
}

func newGoal(kind Kind, n int) *Goal {
	g := &Goal{Kind: kind, N: n, Target: nextMilestone(n)}
	for _, b := range newBadgeFamilies()[string(kind)].Badges {
		if b.Target == g.Target {
			g.Badge = b.Name
		}
	}
	return g
}

// Feats is what a new entry achieved. Zero values mean it did not.
type Feats struct {
	Badges  []EarnedBadge
	BestDay int  // new record for one day
	Kind    Kind // which number BestDay counts
	Streak  int  // days in a row, on the first entry of today
}

// FeatsOf compares an entry just added with the rest of the player's
// history, which includes it.
func FeatsOf(shots []store.ShotLog, added store.ShotLog, now time.Time) Feats {
	f := Feats{Badges: newBadges(shots, added, now)}
	h := history{days: byDay(shots, now), today: calendarDay(now)}
	day := calendarDay(added.TakenAt.In(now.Location()))
	if day.Equal(h.today) && h.days[day] == totalsOf(added) {
		f.Streak = h.streak()
	}

	for _, k := range []struct {
		kind Kind
		pick func(Totals) Count
	}{
		{Made, func(t Totals) Count { return t.Made }},
		{Taken, func(t Totals) Count { return t.Taken }},
	} {
		if !k.pick(totalsOf(added)).Logged {
			continue
		}
		best, others := 0, false
		for d, t := range h.days {
			if c := k.pick(t); c.Logged && !d.Equal(day) {
				best, others = max(best, c.N), true
			}
		}
		if n := k.pick(h.days[day]).N; others && n > best {
			f.BestDay, f.Kind = n, k.kind
			return f
		}
	}
	return f
}
