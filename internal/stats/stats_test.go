package stats

import (
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/mattruggio/hoops/internal/store"
)

// blank stands for a number left out of an entry.
const blank = -1

func shot(t *testing.T, utc string, attempts, makes int) store.ShotLog {
	t.Helper()
	at, err := time.Parse("2006-01-02 15:04", utc)
	if err != nil {
		t.Fatal(err)
	}
	l := store.ShotLog{PlayerID: 1, TakenAt: at}
	if attempts != blank {
		l.Attempts = &attempts
	}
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
		shot(t, "2026-03-04 05:59", 100, 90), // Mar 3, 11:59 PM: the prior week
		shot(t, "2026-03-04 06:00", 10, 5),   // Mar 4, midnight: the first day
		shot(t, "2026-03-11 01:00", 20, 15),  // Mar 10, 8 PM: today
	}
	s := Summarize(shots, Week, now)
	if s.Made.N != 20 || s.Taken.N != 30 || s.ActiveDays != 2 || s.Made.PerDay != 10 {
		t.Errorf("%d of %d over %d days, %d made a day; want 20 of 30 over 2, 10 a day", s.Made.N, s.Taken.N, s.ActiveDays, s.Made.PerDay)
	}
	if s.Made.Previous.N != 90 || s.Taken.Previous.N != 100 {
		t.Errorf("previous = %d of %d, want 90 of 100", s.Made.Previous.N, s.Taken.Previous.N)
	}
	// Clocks change on Mar 8 inside this week.
	bars := s.Taken.Buckets
	if len(bars) != 7 || bars[0].N != 10 || bars[6].N != 20 {
		t.Errorf("bars = %+v, want 7 from 10 to 20", bars)
	}
	if got := ByPlayer(shots, Week, now)[1]; got.Made != s.Made.Count || got.Taken != s.Taken.Count {
		t.Errorf("ByPlayer = %+v, want the same as the summary", got)
	}
}

func TestBlanksAreNotZeros(t *testing.T) {
	now := chicago(t, "2026-06-10 12:00")
	s := Summarize([]store.ShotLog{
		shot(t, "2026-06-08 16:00", 100, blank),
		shot(t, "2026-06-09 16:00", blank, 30),
		shot(t, "2026-06-10 16:00", 40, 10),
	}, Week, now)
	if s.Made.N != 40 || s.Made.PerDay != 20 || s.Taken.N != 140 || s.Taken.PerDay != 70 {
		t.Errorf("made %d at %d a day, taken %d at %d a day; want 40 at 20, 140 at 70", s.Made.N, s.Made.PerDay, s.Taken.N, s.Taken.PerDay)
	}
	if s.Both != (Pair{40, 10}) {
		t.Errorf("percentage uses %+v, want only the entry with both", s.Both)
	}
	if s.ActiveDays != 3 || s.Streak != 3 {
		t.Errorf("%d active days, streak %d, want 3 and 3", s.ActiveDays, s.Streak)
	}
	// Taken is unknown on Jun 9, so its trend averages the other two days.
	if b := s.Taken.Buckets[6]; b.Trend != 70 {
		t.Errorf("taken trend = %v, want 70", b.Trend)
	}
	if b := s.Taken.Buckets[5]; b.Logged || !b.Active {
		t.Errorf("Jun 9 taken = %+v, want active but not logged", b)
	}

	onlyMade := Summarize([]store.ShotLog{shot(t, "2026-06-10 16:00", blank, 0)}, Week, now)
	if !onlyMade.Made.Logged || onlyMade.Taken.Logged {
		t.Errorf("made logged = %v, taken logged = %v, want true and false", onlyMade.Made.Logged, onlyMade.Taken.Logged)
	}
}

func TestTrendLooksBackButNotBeforeTheFirstEntry(t *testing.T) {
	now := chicago(t, "2026-06-10 12:00")
	s := Summarize([]store.ShotLog{
		shot(t, "2026-06-02 18:00", 60, 30),
		shot(t, "2026-06-10 16:00", 70, 35),
	}, Week, now)
	// Jun 4 is the first bar. Tracking began Jun 2, so it averages 3 days.
	if b := s.Taken.Buckets[0]; b.Trend != 20 {
		t.Errorf("first trend = %v, want 60 over 3 days", b.Trend)
	}
	if b := s.Taken.Buckets[6]; b.Trend != 10 {
		t.Errorf("last trend = %v, want 70 over 7 days", b.Trend)
	}
}

func TestStreak(t *testing.T) {
	now := chicago(t, "2026-06-10 12:00")
	yesterday := []store.ShotLog{shot(t, "2026-06-07 18:00", 1, 1), shot(t, "2026-06-08 18:00", 1, 1), shot(t, "2026-06-09 18:00", 1, 1)}
	for name, tc := range map[string]struct {
		shots []store.ShotLog
		want  int
	}{
		"none":              {nil, 0},
		"through yesterday": {yesterday, 3},
		"through today":     {append(yesterday[:3:3], shot(t, "2026-06-10 16:00", 1, 1)), 4},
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
		s := Summarize([]store.ShotLog{shot(t, first, 10, 5), shot(t, "2026-06-10 16:30", 10, 5)}, AllTime, now)
		sum := 0
		for _, b := range s.Taken.Buckets {
			sum += b.N
		}
		if s.Unit != want || sum != 20 || len(s.Taken.Buckets) < 7 {
			t.Errorf("since %s: %d %s bars holding %d, want all 20 shots in %s bars", first, len(s.Taken.Buckets), s.Unit, sum, want)
		}
	}
}
