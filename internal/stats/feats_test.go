package stats

import (
	"testing"

	"github.com/mattruggio/hoops/internal/store"
)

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
		"best day, over 2 entries": {[]store.ShotLog{yesterday, shot(t, "2026-06-10 17:00", blank, 30)}, shot(t, "2026-06-10 18:00", blank, 11), Feats{BestDay: 41, Kind: Made}},
		"best day of shots taken":  {[]store.ShotLog{yesterday}, shot(t, "2026-06-01 18:00", 61, blank), Feats{Milestone: 100, Kind: Taken}},
		"milestone beats best day": {[]store.ShotLog{yesterday}, shot(t, "2026-06-01 18:00", blank, 60), Feats{Milestone: 100, Kind: Made}},
		"highest milestone wins":   {[]store.ShotLog{yesterday}, shot(t, "2026-06-01 18:00", blank, 500), Feats{Milestone: 500, Kind: Made}},
		"blank made sets no best":  {[]store.ShotLog{shot(t, "2026-06-09 18:00", 20, blank)}, shot(t, "2026-06-01 18:00", blank, 5), Feats{}},
	} {
		if got := FeatsOf(append(tc.before, tc.added), tc.added, now); got != tc.want {
			t.Errorf("%s: %+v, want %+v", name, got, tc.want)
		}
	}
}

func TestNextGoal(t *testing.T) {
	if g := NextGoal(Totals{}); g != nil {
		t.Errorf("without entries: %+v, want none", g)
	}
	made := NextGoal(Totals{Made: Count{100, true}, Taken: Count{900, true}})
	if *made != (Goal{Made, 100, 250}) {
		t.Errorf("with both: %+v, want 100 of 250 made", made)
	}
	taken := NextGoal(Totals{Taken: Count{230_000, true}})
	if *taken != (Goal{Taken, 230_000, 300_000}) {
		t.Errorf("only taken: %+v, want 230,000 of 300,000 taken", taken)
	}
}
