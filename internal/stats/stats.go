// Package stats turns shot entries into the dashboard's numbers. Days are
// calendar days in the time zone of the "now" each function is given.
//
// An entry may leave any number blank. Blank means unknown, so it is never
// counted as zero.
package stats

import (
	"slices"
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

// Count is a sum of numbers that may have been left blank. Logged is false
// if all of them were.
type Count struct {
	N      int
	Logged bool
}

func (c Count) plus(o Count) Count { return Count{c.N + o.N, c.Logged || o.Logged} }

func countOf(n *int) Count {
	if n == nil {
		return Count{}
	}
	return Count{*n, true}
}

// Totals adds up entries. The zero value means there were none.
type Totals struct {
	Active                bool // has any entries
	Made, Pushups         Count
	WallSits, WorkoutTime Count // in seconds
}

func (t Totals) plus(o Totals) Totals {
	return Totals{t.Active || o.Active, t.Made.plus(o.Made), t.Pushups.plus(o.Pushups), t.WallSits.plus(o.WallSits), t.WorkoutTime.plus(o.WorkoutTime)}
}

// TotalsOf is one entry's numbers.
func TotalsOf(l store.ShotLog) Totals {
	return Totals{
		Active: true, Made: countOf(l.Makes), Pushups: countOf(l.Pushups),
		WallSits: countOf(l.WallSitSeconds), WorkoutTime: countOf(l.WorkoutSeconds),
	}
}

// FromStore turns totals added up by the database into a map by player.
func FromStore(sums []store.PlayerTotals) map[int64]Totals {
	totals := map[int64]Totals{}
	for _, t := range sums {
		totals[t.PlayerID] = TotalsOf(store.ShotLog{
			Makes: t.Makes, Pushups: t.Pushups, WallSitSeconds: t.WallSitSeconds, WorkoutSeconds: t.WorkoutSeconds,
		})
	}
	return totals
}

// Bucket is one bar of a chart.
type Bucket struct {
	Day time.Time // first calendar day, as midnight UTC
	Count
	Active   bool    // has entries, even if all left this number blank
	Trend    float64 // average per unit over the last Window units
	HasTrend bool
}

// Series is everything about one of the numbers, such as shots made.
type Series struct {
	Count
	Previous Count // the period just before
	PerDay   int   // average over days that logged it
	Best     int
	BestDay  time.Time
	Buckets  []Bucket
}

type Summary struct {
	Range                 Range
	Unit                  Unit
	Made, Pushups         Series
	WallSits, WorkoutTime Series // in seconds
	ShotPaces             []ShotPace
	Entries, Timed        int // entries in the range, and how many logged a workout time
	ActiveDays            int
	Streak                int // days in a row with entries, through today or yesterday
}

// history is entries grouped by day and by chart unit.
type history struct {
	days, units  map[time.Time]Totals
	unit         Unit
	before       time.Time // start of the comparison period
	start, today time.Time
}

// Summarize needs the whole history: trends and comparisons look back past
// the start of the range.
func Summarize(shots []store.ShotLog, r Range, now time.Time) Summary {
	h := history{days: byDay(shots, now), units: map[time.Time]Totals{}, unit: ByDay, today: calendarDay(now)}
	first := h.today
	for d := range h.days {
		if d.Before(first) {
			first = d
		}
	}
	h.start = h.today.AddDate(0, 0, 1-r.Days())
	h.before = h.start.AddDate(0, 0, -r.Days())
	if r == AllTime {
		h.start = first
		if week := h.today.AddDate(0, 0, -6); h.start.After(week) {
			h.start = week
		}
		h.before = h.start
		switch n := int(h.today.Sub(h.start).Hours() / 24); {
		case n > 730:
			h.unit = ByMonth
		case n > 92:
			h.unit = ByWeek
		}
	}

	sum := Summary{Range: r, Unit: h.unit, Streak: h.streak()}
	for d, t := range h.days {
		u := h.unit.start(d)
		h.units[u] = h.units[u].plus(t)
		if h.inRange(d) {
			sum.ActiveDays++
		}
	}
	for _, l := range shots {
		if h.inRange(calendarDay(l.TakenAt.In(now.Location()))) {
			sum.Entries++
			if l.WorkoutSeconds != nil {
				sum.Timed++
			}
		}
	}
	sum.Made = h.series(func(t Totals) Count { return t.Made })
	sum.Pushups = h.series(func(t Totals) Count { return t.Pushups })
	sum.WallSits = h.series(func(t Totals) Count { return t.WallSits })
	sum.WorkoutTime = h.series(func(t Totals) Count { return t.WorkoutTime })
	sum.ShotPaces = h.shotPaces(first)
	return sum
}

// ShotPace is the number of recorded makes per calendar day. Months is zero
// for all time.
type ShotPace struct {
	Months int
	PerDay float64
}

func (h history) shotPaces(first time.Time) []ShotPace {
	var paces []ShotPace
	for _, months := range []int{3, 6, 9, 12, 0} {
		start := first
		if months > 0 {
			cutoff := h.today.AddDate(0, -months, 0)
			if cutoff.Day() != h.today.Day() {
				// Clamp a month-end overflow to the last day of the target month.
				cutoff = cutoff.AddDate(0, 0, -cutoff.Day())
			}
			if day := cutoff.AddDate(0, 0, 1); day.After(start) {
				start = day
			}
		}
		var made Count
		for d, totals := range h.days {
			if !d.Before(start) && !d.After(h.today) {
				made = made.plus(totals.Made)
			}
		}
		if months == 0 && !made.Logged {
			return nil
		}
		days := h.today.Sub(start)/(24*time.Hour) + 1
		paces = append(paces, ShotPace{Months: months, PerDay: float64(made.N) / float64(days)})
	}
	return paces
}

func (h history) inRange(d time.Time) bool    { return !d.Before(h.start) && !d.After(h.today) }
func (h history) inPrevious(d time.Time) bool { return !d.Before(h.before) && d.Before(h.start) }

func (h history) series(pick func(Totals) Count) Series {
	var s Series
	days := 0
	first := h.today
	for d, t := range h.days {
		c := pick(t)
		if !c.Logged {
			continue
		}
		if d.Before(first) {
			first = d
		}
		switch {
		case h.inRange(d):
			s.Count = s.Count.plus(c)
			if days == 0 || c.N > s.Best || c.N == s.Best && d.After(s.BestDay) {
				s.Best, s.BestDay = c.N, d
			}
			days++
		case h.inPrevious(d):
			s.Previous = s.Previous.plus(c)
		}
	}
	if days > 0 {
		s.PerDay = (s.N + days/2) / days
	}

	firstUnit := h.unit.start(first)
	for d := h.unit.start(h.start); !d.After(h.today); d = h.unit.add(d, 1) {
		b := Bucket{Day: d, Count: pick(h.units[d]), Active: h.units[d].Active}
		sum, n := 0, 0
		for i := range h.unit.Window() {
			u := h.unit.add(d, -i)
			t := h.units[u]
			// Days before tracking began and days left blank are unknown.
			// A day without entries is a day off, which counts as zero.
			if u.Before(firstUnit) || t.Active && !pick(t).Logged {
				continue
			}
			sum += pick(t).N
			n++
		}
		if n > 0 {
			b.Trend, b.HasTrend = float64(sum)/float64(n), true
		}
		s.Buckets = append(s.Buckets, b)
	}
	return s
}

func (h history) streak() int {
	d := h.today
	if !h.days[d].Active {
		d = d.AddDate(0, 0, -1)
	}
	n := 0
	for ; h.days[d].Active; d = d.AddDate(0, 0, -1) {
		n++
	}
	return n
}

// ByPlayer totals each player's entries in the range.
func ByPlayer(shots []store.ShotLog, r Range, now time.Time) map[int64]Totals {
	since := r.Since(now)
	totals := map[int64]Totals{}
	for _, l := range shots {
		if !l.TakenAt.Before(since) {
			totals[l.PlayerID] = totals[l.PlayerID].plus(TotalsOf(l))
		}
	}
	return totals
}

// Day is everything logged on one calendar day.
type Day struct {
	Date time.Time // as midnight UTC
	Totals
	Shots []store.ShotLog // newest first
}

// Days groups entries, given oldest first, by their day in a time zone. The
// newest day comes first.
func Days(shots []store.ShotLog, loc *time.Location) []Day {
	var days []Day
	for _, l := range slices.Backward(shots) {
		date := calendarDay(l.TakenAt.In(loc))
		if n := len(days); n == 0 || !days[n-1].Date.Equal(date) {
			days = append(days, Day{Date: date})
		}
		d := &days[len(days)-1]
		d.Totals = d.Totals.plus(TotalsOf(l))
		d.Shots = append(d.Shots, l)
	}
	return days
}

func byDay(shots []store.ShotLog, now time.Time) map[time.Time]Totals {
	days := map[time.Time]Totals{}
	for _, l := range shots {
		d := calendarDay(l.TakenAt.In(now.Location()))
		days[d] = days[d].plus(TotalsOf(l))
	}
	return days
}

// calendarDay is t's date as midnight UTC. UTC has no clock changes, so
// adding days to it is always exact.
func calendarDay(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}
