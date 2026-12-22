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

// reached is the highest milestone passed going from before to after, or 0.
func reached(before, after int) int {
	highest := 0
	for m := nextMilestone(before); m <= after; m = nextMilestone(m) {
		highest = m
	}
	return highest
}

// Goal is a player's next milestone for shots made, ever.
type Goal struct {
	Made, Target int
}

// NextGoal is nil before the first entry.
func NextGoal(allTime Total) *Goal {
	if allTime.Taken == 0 {
		return nil
	}
	return &Goal{allTime.Made, nextMilestone(allTime.Made)}
}

// Kind is which number a feat is about.
type Kind string

const (
	Made  Kind = "made"
	Taken Kind = "taken"
)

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
	days := byDay(shots, now)
	day := calendarDay(added.TakenAt.In(now.Location()))
	entry := totalOf(added)
	if today := calendarDay(now); day.Equal(today) && days[day] == entry {
		f.Streak = streak(days, today)
	}

	var all, best Total
	for d, t := range days {
		all = all.plus(t)
		if !d.Equal(day) {
			best = Total{Taken: max(best.Taken, t.Taken), Made: max(best.Made, t.Made)}
		}
	}
	otherDays := len(days) > 1
	if m := reached(all.Made-entry.Made, all.Made); m > 0 {
		f.Milestone, f.Kind = m, Made
	} else if m := reached(all.Taken-entry.Taken, all.Taken); m > 0 {
		f.Milestone, f.Kind = m, Taken
	} else if n := days[day].Made; otherDays && n > best.Made {
		f.BestDay, f.Kind = n, Made
	} else if n := days[day].Taken; otherDays && n > best.Taken {
		f.BestDay, f.Kind = n, Taken
	}
	return f
}
