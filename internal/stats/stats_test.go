package stats

import (
	"slices"
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/mattruggio/hoops/internal/store"
)

// blank stands for a number left out of an entry.
const blank = -1

func shot(t *testing.T, utc string, makes int) store.ShotLog {
	t.Helper()
	at, err := time.Parse("2006-01-02 15:04", utc)
	if err != nil {
		t.Fatal(err)
	}
	l := store.ShotLog{PlayerID: 1, TakenAt: at}
	if makes != blank {
		l.Makes = &makes
	}
	return l
}

func chicago(t *testing.T, local string) time.Time {
	t.Helper()
	loc, err := time.LoadLocation("America/Chicago")
	if err != nil {
		t.Fatal(err)
	}
	now, err := time.ParseInLocation("2006-01-02 15:04", local, loc)
	if err != nil {
		t.Fatal(err)
	}
	return now
}

func TestSummarizeUsesLocalDays(t *testing.T) {
	now := chicago(t, "2026-03-10 20:00")
	shots := []store.ShotLog{
		shot(t, "2026-03-04 05:59", 90), // Mar 3, 11:59 PM: the prior week
		shot(t, "2026-03-04 06:00", 5),  // Mar 4, midnight: the first day
		shot(t, "2026-03-11 01:00", 15), // Mar 10, 8 PM: today
	}
	s := Summarize(shots, Week, now)
	if s.Made.N != 20 || s.ActiveDays != 2 || s.Made.PerDay != 10 {
		t.Errorf("%d made over %d days, %d a day; want 20 over 2, 10 a day", s.Made.N, s.ActiveDays, s.Made.PerDay)
	}
	if s.Made.Previous.N != 90 {
		t.Errorf("previous = %d, want 90", s.Made.Previous.N)
	}
	// Clocks change on Mar 8 inside this week.
	bars := s.Made.Buckets
	if len(bars) != 7 || bars[0].N != 5 || bars[6].N != 15 {
		t.Errorf("bars = %+v, want 7 from 5 to 15", bars)
	}
	if got := ByPlayer(shots, Week, now)[1]; got.Made != s.Made.Count {
		t.Errorf("ByPlayer = %+v, want the same as the summary", got)
	}
}

func TestBlanksAreNotZeros(t *testing.T) {
	now := chicago(t, "2026-06-10 12:00")
	pushups := 20
	noMakes := shot(t, "2026-06-09 16:00", blank)
	noMakes.Pushups = &pushups
	s := Summarize([]store.ShotLog{
		shot(t, "2026-06-08 16:00", 100),
		noMakes,
		shot(t, "2026-06-10 16:00", 40),
	}, Week, now)
	if s.Made.N != 140 || s.Made.PerDay != 70 || s.Pushups.N != 20 || s.Pushups.PerDay != 20 {
		t.Errorf("made %d at %d a day, %d push-ups at %d a day; want 140 at 70, 20 at 20", s.Made.N, s.Made.PerDay, s.Pushups.N, s.Pushups.PerDay)
	}
	if s.ActiveDays != 3 || s.Streak != 3 {
		t.Errorf("%d active days, streak %d, want 3 and 3", s.ActiveDays, s.Streak)
	}
	// Made is unknown on Jun 9, so its trend averages the other two days.
	if b := s.Made.Buckets[6]; b.Trend != 70 {
		t.Errorf("trend = %v, want 70", b.Trend)
	}
	if b := s.Made.Buckets[5]; b.Logged || !b.Active {
		t.Errorf("Jun 9 = %+v, want active but not logged", b)
	}

	zero := Summarize([]store.ShotLog{shot(t, "2026-06-10 16:00", 0)}, Week, now)
	if !zero.Made.Logged || zero.Pushups.Logged {
		t.Errorf("made logged = %v, push-ups logged = %v, want true and false", zero.Made.Logged, zero.Pushups.Logged)
	}
}

func TestCalendarDayShotPaceWindows(t *testing.T) {
	now := chicago(t, "2026-05-31 12:00")
	s := Summarize([]store.ShotLog{
		shot(t, "2025-05-17 17:00", 15),
		shot(t, "2025-08-31 17:00", 92),
		shot(t, "2025-11-30 18:00", 91),
		shot(t, "2026-03-01 05:59", 90), // Still Feb 28 locally.
		shot(t, "2026-05-31 15:00", 40),
		shot(t, "2026-05-31 16:00", 52),
		shot(t, "2026-06-01 17:00", 300),
	}, Week, now)
	want := []ShotPace{{3, 1}, {6, 1}, {9, 1}, {12, 1}, {0, 1}}
	if !slices.Equal(s.ShotPaces, want) {
		t.Errorf("calendar paces = %v, want %v", s.ShotPaces, want)
	}
	if s.Made.PerDay != 92 {
		t.Errorf("logged-day average = %d, want 92", s.Made.PerDay)
	}
}

func TestCalendarDayShotPaceStartsAtFirstEntry(t *testing.T) {
	now := chicago(t, "2026-03-10 20:00")
	conditioning := shot(t, "2026-03-07 06:00", blank)
	pushups := 20
	conditioning.Pushups = &pushups
	shots := []store.ShotLog{
		conditioning,
		shot(t, "2026-03-11 01:00", 10), // Mar 10 locally, four days after counting Mar 7.
	}
	s := Summarize(shots, AllTime, now)
	want := []ShotPace{{3, 2.5}, {6, 2.5}, {9, 2.5}, {12, 2.5}, {0, 2.5}}
	if !slices.Equal(s.ShotPaces, want) {
		t.Errorf("calendar paces = %v, want %v", s.ShotPaces, want)
	}
	if got := Summarize(shots[:1], AllTime, now).ShotPaces; len(got) != 0 {
		t.Errorf("conditioning without shots got calendar paces %v", got)
	}
}

func TestCalendarDayShotPaceShowsInactiveWindows(t *testing.T) {
	now := chicago(t, "2026-06-10 12:00")
	s := Summarize([]store.ShotLog{shot(t, "2025-06-11 17:00", 365)}, Month, now)
	want := []ShotPace{{3, 0}, {6, 0}, {9, 0}, {12, 1}, {0, 1}}
	if !slices.Equal(s.ShotPaces, want) {
		t.Errorf("calendar paces = %v, want %v", s.ShotPaces, want)
	}
}

func TestTrendLooksBackButNotBeforeTheFirstEntry(t *testing.T) {
	now := chicago(t, "2026-06-10 12:00")
	s := Summarize([]store.ShotLog{
		shot(t, "2026-06-02 18:00", 60),
		shot(t, "2026-06-10 16:00", 70),
	}, Week, now)
	// Jun 4 is the first bar. Tracking began Jun 2, so it averages 3 days.
	if b := s.Made.Buckets[0]; b.Trend != 20 {
		t.Errorf("first trend = %v, want 60 over 3 days", b.Trend)
	}
	if b := s.Made.Buckets[6]; b.Trend != 10 {
		t.Errorf("last trend = %v, want 70 over 7 days", b.Trend)
	}
}

func TestStreak(t *testing.T) {
	now := chicago(t, "2026-06-10 12:00")
	yesterday := []store.ShotLog{shot(t, "2026-06-07 18:00", 1), shot(t, "2026-06-08 18:00", 1), shot(t, "2026-06-09 18:00", 1)}
	for name, tc := range map[string]struct {
		shots []store.ShotLog
		want  int
	}{
		"none":              {nil, 0},
		"through yesterday": {yesterday, 3},
		"through today":     {append(yesterday[:3:3], shot(t, "2026-06-10 16:00", 1)), 4},
		"broken":            {yesterday[:2], 0},
	} {
		if got := Summarize(tc.shots, Week, now).Streak; got != tc.want {
			t.Errorf("%s: streak = %d, want %d", name, got, tc.want)
		}
	}
}

func TestAllTimeWidensItsBars(t *testing.T) {
	now := chicago(t, "2026-06-10 12:00")
	for first, want := range map[string]Unit{
		"2026-06-10 16:00": ByDay,
		"2026-01-10 16:00": ByWeek,
		"2019-01-31 16:00": ByMonth,
	} {
		s := Summarize([]store.ShotLog{shot(t, first, 5), shot(t, "2026-06-10 16:30", 5)}, AllTime, now)
		sum := 0
		for _, b := range s.Made.Buckets {
			sum += b.N
		}
		if s.Unit != want || sum != 10 || len(s.Made.Buckets) < 7 {
			t.Errorf("since %s: %d %s bars holding %d, want all 10 shots in %s bars", first, len(s.Made.Buckets), s.Unit, sum, want)
		}
	}
}
