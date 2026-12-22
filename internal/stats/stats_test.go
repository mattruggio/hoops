package stats

import (
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/mattruggio/hoops/internal/store"
)

func shot(t *testing.T, utc string, taken, made int) store.ShotLog {
	t.Helper()
	at, err := time.Parse("2006-01-02 15:04", utc)
	if err != nil {
		t.Fatal(err)
	}
	return store.ShotLog{PlayerID: 1, TakenAt: at, Attempts: taken, Makes: made}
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
	if s.Total != (Total{30, 20}) || s.ActiveDays != 2 || s.PerDay(s.Total.Made) != 10 {
		t.Errorf("total %+v over %d days, want 20 of 30 over 2", s.Total, s.ActiveDays)
	}
	if s.Previous != (Total{100, 90}) {
		t.Errorf("previous = %+v, want 90 of 100", s.Previous)
	}
	if s.BestMade.N != 15 || s.BestMade.Day.Day() != 10 {
		t.Errorf("best = %+v, want 15 on Mar 10", s.BestMade)
	}
	// Clocks change on Mar 8 inside this week.
	if len(s.Buckets) != 7 || s.Buckets[0].Taken != 10 || s.Buckets[6].Taken != 20 {
		t.Errorf("bars = %+v, want 7 from 10 to 20", s.Buckets)
	}
	if got := ByPlayer(shots, Week, now)[1]; got != s.Total {
		t.Errorf("ByPlayer = %+v, want the same as the summary", got)
	}
}

func TestTrendLooksBackButNotBeforeTheFirstEntry(t *testing.T) {
	now := chicago(t, "2026-06-10 12:00")
	s := Summarize([]store.ShotLog{
		shot(t, "2026-06-02 18:00", 70, 35),
		shot(t, "2026-06-10 16:00", 30, 30),
	}, Week, now)
	// Jun 4 is the first bar. Tracking began Jun 2, so it averages 3 days.
	if b := s.Buckets[0]; b.Trend != (Total{70, 35}) || b.TrendUnits != 3 {
		t.Errorf("first trend = %+v over %d days, want 35 of 70 over 3", b.Trend, b.TrendUnits)
	}
	if b := s.Buckets[6]; b.Trend != (Total{30, 30}) || b.TrendUnits != 7 {
		t.Errorf("last trend = %+v over %d days, want 30 of 30 over 7", b.Trend, b.TrendUnits)
	}
}

func TestStreak(t *testing.T) {
	now := chicago(t, "2026-06-10 12:00")
	yesterday := []store.ShotLog{shot(t, "2026-06-07 18:00", 1, 0), shot(t, "2026-06-08 18:00", 1, 1), shot(t, "2026-06-09 18:00", 1, 1)}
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
		sum := Total{}
		for _, b := range s.Buckets {
			sum = sum.plus(b.Total)
		}
		if s.Unit != want || sum != (Total{20, 10}) || len(s.Buckets) < 7 {
			t.Errorf("since %s: %d %s bars holding %+v, want every shot in %s bars", first, len(s.Buckets), s.Unit, sum, want)
		}
	}
}

func TestFeats(t *testing.T) {
	now := chicago(t, "2026-06-10 20:00")
	yesterday := shot(t, "2026-06-09 18:00", 60, 40)
	for name, tc := range map[string]struct {
		before []store.ShotLog
		added  store.ShotLog
		want   Feats
	}{
		"first ever":               {nil, shot(t, "2026-06-10 18:00", 50, 20), Feats{First: true, Streak: 1}},
		"streak":                   {[]store.ShotLog{yesterday}, shot(t, "2026-06-10 18:00", 30, 20), Feats{Streak: 2}},
		"second entry of today":    {[]store.ShotLog{yesterday, shot(t, "2026-06-10 17:00", 5, 5)}, shot(t, "2026-06-10 18:00", 5, 5), Feats{}},
		"filling in an old day":    {[]store.ShotLog{yesterday}, shot(t, "2026-06-01 18:00", 5, 5), Feats{}},
		"best day, over 2 entries": {[]store.ShotLog{shot(t, "2026-06-01 18:00", 10, 10), shot(t, "2026-06-10 17:00", 8, 8)}, shot(t, "2026-06-10 18:00", 5, 5), Feats{BestDay: 13, Kind: Made}},
		"best day of shots taken":  {[]store.ShotLog{shot(t, "2026-06-01 18:00", 10, 10)}, shot(t, "2026-06-02 18:00", 11, 5), Feats{BestDay: 11, Kind: Taken}},
		"100 taken":                {[]store.ShotLog{yesterday}, shot(t, "2026-06-01 18:00", 61, 45), Feats{Milestone: 100, Kind: Taken}},
		"100 made comes first":     {[]store.ShotLog{yesterday}, shot(t, "2026-06-01 18:00", 60, 60), Feats{Milestone: 100, Kind: Made}},
		"highest milestone wins":   {[]store.ShotLog{yesterday}, shot(t, "2026-06-01 18:00", 500, 500), Feats{Milestone: 500, Kind: Made}},
	} {
		if got := FeatsOf(append(tc.before, tc.added), tc.added, now); got != tc.want {
			t.Errorf("%s: %+v, want %+v", name, got, tc.want)
		}
	}
}

func TestNextGoal(t *testing.T) {
	if g := NextGoal(Total{}); g != nil {
		t.Errorf("without entries: %+v, want none", g)
	}
	for made, want := range map[int]int{0: 100, 100: 250, 230_000: 300_000} {
		if g := NextGoal(Total{Taken: made + 1, Made: made}); g.Target != want {
			t.Errorf("after %d: %d, want %d", made, g.Target, want)
		}
	}
}
