// Package stats turns shot entries into the dashboard's numbers. Days are
// calendar days in the time zone of the "now" each function is given.
package stats

import (
	"time"

	"github.com/mattruggio/hoops/internal/store"
)

type Range string

const (
	Week    Range = "7d"
	Month   Range = "30d"
	Quarter Range = "90d"
	AllTime Range = "all"
)

var Ranges = []Range{Week, Month, Quarter, AllTime}

func ParseRange(s string) Range {
	for _, r := range Ranges {
		if s == string(r) {
			return r
		}
	}
	return Month
}

// Days is how many days the range covers including today, 0 for all time.
func (r Range) Days() int {
	switch r {
	case Week:
		return 7
	case Quarter:
		return 90
	case AllTime:
		return 0
	}
	return 30
}

// Since is the moment the range starts, the zero time for all time.
func (r Range) Since(now time.Time) time.Time {
	if r == AllTime {
		return time.Time{}
	}
	y, m, d := now.Date()
	return time.Date(y, m, d-r.Days()+1, 0, 0, 0, 0, now.Location())
}

// Unit is how much time one bar of a chart covers.
type Unit string

const (
	ByDay   Unit = "day"
	ByWeek  Unit = "week"
	ByMonth Unit = "month"
)

func (u Unit) start(day time.Time) time.Time {
	switch u {
	case ByWeek:
		return day.AddDate(0, 0, -(int(day.Weekday())+6)%7) // Monday
	case ByMonth:
		return day.AddDate(0, 0, 1-day.Day())
	}
	return day
}

func (u Unit) add(day time.Time, n int) time.Time {
	switch u {
	case ByWeek:
		return day.AddDate(0, 0, 7*n)
	case ByMonth:
		return day.AddDate(0, n, 0)
	}
	return day.AddDate(0, 0, n)
}

// Window is how many units the trend lines average over.
func (u Unit) Window() int {
	switch u {
	case ByWeek:
		return 4
	case ByMonth:
		return 3
	}
	return 7
}

// Total adds up entries. Every entry has at least one shot taken, so none
// taken means no entries.
type Total struct {
	Taken, Made int
}

// Percent is the field goal percentage, 0 without shots.
func (t Total) Percent() float64 {
	if t.Taken == 0 {
		return 0
	}
	return 100 * float64(t.Made) / float64(t.Taken)
}

func (t Total) plus(o Total) Total { return Total{t.Taken + o.Taken, t.Made + o.Made} }

func totalOf(l store.ShotLog) Total { return Total{Taken: l.Attempts, Made: l.Makes} }

// Bucket is one bar of a chart.
type Bucket struct {
	Day time.Time // first calendar day, as midnight UTC
	Total
	// Trend sums the last Window units through this one, and TrendUnits is
	// how many of those the player had started tracking by.
	Trend      Total
	TrendUnits int
}

// Best is a record for one day.
type Best struct {
	N   int
	Day time.Time
}

func (b *Best) update(n int, day time.Time) {
	if n > b.N || n == b.N && day.After(b.Day) {
		*b = Best{n, day}
	}
}

type Summary struct {
	Range               Range
	Unit                Unit
	Buckets             []Bucket
	Total               Total
	Previous            Total // the period just before
	ActiveDays          int
	BestMade, BestTaken Best
	Streak              int // days in a row with shots, through today or yesterday
}

// PerDay averages a total over the days with shots.
func (s Summary) PerDay(n int) int {
	if s.ActiveDays == 0 {
		return 0
	}
	return (n + s.ActiveDays/2) / s.ActiveDays
}

// Summarize needs the whole history: trends and comparisons look back past
// the start of the range.
func Summarize(shots []store.ShotLog, r Range, now time.Time) Summary {
	today := calendarDay(now)
	days := byDay(shots, now)
	first := today
	for d := range days {
		if d.Before(first) {
			first = d
		}
	}

	sum := Summary{Range: r, Unit: ByDay, Streak: streak(days, today)}
	start := today.AddDate(0, 0, 1-r.Days())
	before := start.AddDate(0, 0, -r.Days())
	if r == AllTime {
		start = first
		if week := today.AddDate(0, 0, -6); start.After(week) {
			start = week
		}
		before = start
		switch n := int(today.Sub(start).Hours() / 24); {
		case n > 730:
			sum.Unit = ByMonth
		case n > 92:
			sum.Unit = ByWeek
		}
	}

	units := map[time.Time]Total{}
	for d, t := range days {
		u := sum.Unit.start(d)
		units[u] = units[u].plus(t)
		switch {
		case d.After(today) || d.Before(before):
		case d.Before(start):
			sum.Previous = sum.Previous.plus(t)
		default:
			sum.Total = sum.Total.plus(t)
			sum.ActiveDays++
			sum.BestMade.update(t.Made, d)
			sum.BestTaken.update(t.Taken, d)
		}
	}

	firstUnit := sum.Unit.start(first)
	for d := sum.Unit.start(start); !d.After(today); d = sum.Unit.add(d, 1) {
		b := Bucket{Day: d, Total: units[d]}
		for i := range sum.Unit.Window() {
			if u := sum.Unit.add(d, -i); !u.Before(firstUnit) {
				b.Trend = b.Trend.plus(units[u])
				b.TrendUnits++
			}
		}
		sum.Buckets = append(sum.Buckets, b)
	}
	return sum
}

// ByPlayer totals each player's entries in the range.
func ByPlayer(shots []store.ShotLog, r Range, now time.Time) map[int64]Total {
	since := r.Since(now)
	totals := map[int64]Total{}
	for _, l := range shots {
		if !l.TakenAt.Before(since) {
			totals[l.PlayerID] = totals[l.PlayerID].plus(totalOf(l))
		}
	}
	return totals
}

func byDay(shots []store.ShotLog, now time.Time) map[time.Time]Total {
	days := map[time.Time]Total{}
	for _, l := range shots {
		d := calendarDay(l.TakenAt.In(now.Location()))
		days[d] = days[d].plus(totalOf(l))
	}
	return days
}

func streak(days map[time.Time]Total, today time.Time) int {
	d := today
	if days[d].Taken == 0 {
		d = d.AddDate(0, 0, -1)
	}
	n := 0
	for ; days[d].Taken > 0; d = d.AddDate(0, 0, -1) {
		n++
	}
	return n
}

// calendarDay is t's date as midnight UTC. UTC has no clock changes, so
// adding days to it is always exact.
func calendarDay(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}
