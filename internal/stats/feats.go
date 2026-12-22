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

// reached is the highest milestone passed going from before to after, or 0.
func reached(before, after int) int {
	highest := 0
	for m := nextMilestone(before); m <= after; m = nextMilestone(m) {
		highest = m
	}
	return highest
}

// Goal is a player's next all-time milestone.
type Goal struct {
	Kind   Kind
	N      int
	Target int
}

// NextGoal follows shots made, or shots taken for players who only log
// those. It returns nil before the first entry.
func NextGoal(allTime Totals) *Goal {
	switch {
	case allTime.Made.Logged:
		return &Goal{Made, allTime.Made.N, nextMilestone(allTime.Made.N)}
	case allTime.Taken.Logged:
		return &Goal{Taken, allTime.Taken.N, nextMilestone(allTime.Taken.N)}
	}
	return nil
}

// Feats is what a new entry achieved. Zero values mean it did not.
type Feats struct {
	First     bool // the player's first entry ever
	Milestone int  // all-time total just reached
	BestDay   int  // new record for one day
	Kind      Kind // which number Milestone or BestDay counts
	Streak    int  // days in a row, on the first entry of today
}

// FeatsOf compares an entry just added with the rest of the player's
// history, which includes it.
func FeatsOf(shots []store.ShotLog, added store.ShotLog, now time.Time) Feats {
	f := Feats{First: len(shots) == 1}
	h := history{days: map[time.Time]Totals{}, today: calendarDay(now)}
	day := calendarDay(added.TakenAt.In(now.Location()))
	var all Totals
	sameDay := 0
	for _, l := range shots {
		d := calendarDay(l.TakenAt.In(now.Location()))
		h.days[d] = h.days[d].plus(totalsOf(l))
		all = all.plus(totalsOf(l))
		if d.Equal(day) {
			sameDay++
		}
	}
	if day.Equal(h.today) && sameDay == 1 {
		f.Streak = h.streak()
	}

	kinds := []struct {
		kind Kind
		pick func(Totals) Count
	}{
		{Made, func(t Totals) Count { return t.Made }},
		{Taken, func(t Totals) Count { return t.Taken }},
	}
	for _, k := range kinds {
		n := k.pick(totalsOf(added))
		if total := k.pick(all).N; n.Logged {
			if f.Milestone = reached(total-n.N, total); f.Milestone > 0 {
				f.Kind = k.kind
				return f
			}
		}
	}
	for _, k := range kinds {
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
