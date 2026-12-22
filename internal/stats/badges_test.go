package stats

import (
	"fmt"
	"strings"
	"testing"

	"github.com/mattruggio/hoops/internal/store"
)

// badgeNames lists badges with the day each was earned.
func badgeNames(earned []EarnedBadge) string {
	var names []string
	for _, b := range earned {
		names = append(names, b.Name+" "+b.Earned.Format("Jan2"))
	}
	return strings.Join(names, ", ")
}

func TestBadgesAreEarnedOnTheDayTheyWereReached(t *testing.T) {
	now := chicago(t, "2026-06-10 20:00")
	families := Badges([]store.ShotLog{
		shot(t, "2026-06-08 18:00", blank, 60),
		shot(t, "2026-06-10 18:00", blank, 30), // logged out of order
		shot(t, "2026-06-09 18:00", blank, 39),
		shot(t, "2026-06-11 00:30", blank, 1), // still Jun 10 in Chicago
	}, now)
	want := "Century Club Jun10, Three-Peat Jun10, Day One Jun8, Good Day Jun8"
	if got := badgeNames(Earned(families)); got != want {
		t.Errorf("earned %s, want %s", got, want)
	}
	for _, f := range families {
		if f.Key == "taken" {
			t.Error("shows badges for shots taken, which were never logged")
		}
		if f.Key == "made" && (f.Value != 130 || !f.Badges[0].New || f.Badges[1].New) {
			t.Errorf("made = %+v, want 130 with the first badge new today", f)
		}
	}
	if Badges(nil, now) != nil {
		t.Error("badges without entries")
	}
}

func TestWeeklyStreaksAllowRestDays(t *testing.T) {
	now := chicago(t, "2026-06-30 20:00")
	// Mondays start weeks: a Monday, a Sunday, a Wednesday, and a Friday in
	// four weeks running.
	weekly := []string{"2026-06-01", "2026-06-14", "2026-06-17", "2026-06-26"}
	var shots []store.ShotLog
	for _, d := range weekly {
		shots = append(shots, shot(t, d+" 18:00", 5, blank))
	}
	if got := badgeNames(Earned(Badges(shots, now))); got != "Regular Jun26, Day One Jun1" {
		t.Errorf("four weeks: %s", got)
	}
	if got := badgeNames(Earned(Badges(append(shots[:2:2], shots[3]), now))); got != "Day One Jun1" {
		t.Errorf("with a week missed: %s", got)
	}
}

func TestBadgesCoverEveryMilestone(t *testing.T) {
	names := map[string]bool{}
	for key, f := range newBadgeFamilies() {
		for i, b := range f.Badges {
			if names[b.Name] {
				t.Errorf("two badges are called %s", b.Name)
			}
			names[b.Name] = true
			if (key == "made" || key == "taken") && b.Target != milestones[i] {
				t.Errorf("%s is for %d, but that milestone is %d", b.Name, b.Target, milestones[i])
			}
		}
	}
}

func TestFeats(t *testing.T) {
	now := chicago(t, "2026-06-10 20:00")
	yesterday := shot(t, "2026-06-09 18:00", 60, 40)
	for name, tc := range map[string]struct {
		before []store.ShotLog
		added  store.ShotLog
		want   string
	}{
		"first ever":               {nil, shot(t, "2026-06-10 18:00", 50, 20), "[Day One] best 0 streak 1"},
		"streak":                   {[]store.ShotLog{yesterday}, shot(t, "2026-06-10 18:00", 30, 20), "[] best 0 streak 2"},
		"second entry of today":    {[]store.ShotLog{yesterday, shot(t, "2026-06-10 17:00", 5, 5)}, shot(t, "2026-06-10 18:00", 5, 5), "[] best 0 streak 0"},
		"same numbers again":       {[]store.ShotLog{yesterday}, yesterday, "[Getting Loose Good Day] best 0 streak 0"},
		"best day, over 2 entries": {[]store.ShotLog{yesterday, shot(t, "2026-06-10 17:00", blank, 30)}, shot(t, "2026-06-10 18:00", blank, 11), "[] best 41made streak 0"},
		"best day of shots taken":  {[]store.ShotLog{shot(t, "2026-06-09 18:00", 20, blank)}, shot(t, "2026-06-01 18:00", 21, blank), "[] best 21taken streak 0"},
		"several badges":           {[]store.ShotLog{yesterday}, shot(t, "2026-06-01 18:00", blank, 500), "[Century Club Finding Rhythm Heating Up Good Day Triple Digits Big-Time Day Career Day] best 500made streak 0"},
		"blank made sets no best":  {[]store.ShotLog{shot(t, "2026-06-09 18:00", 20, blank)}, shot(t, "2026-06-01 18:00", blank, 5), "[] best 0 streak 0"},
	} {
		f := FeatsOf(append(tc.before, tc.added), tc.added, now)
		var badges []string
		for _, b := range f.Badges {
			badges = append(badges, b.Name)
		}
		if got := fmt.Sprintf("[%s] best %d%s streak %d", strings.Join(badges, " "), f.BestDay, f.Kind, f.Streak); got != tc.want {
			t.Errorf("%s: %s, want %s", name, got, tc.want)
		}
	}
}

func TestNextGoal(t *testing.T) {
	if g := NextGoal(Totals{}); g != nil {
		t.Errorf("without entries: %+v, want none", g)
	}
	made := NextGoal(Totals{Made: Count{100, true}, Taken: Count{900, true}})
	if *made != (Goal{Made, 100, 250, "Finding Rhythm"}) {
		t.Errorf("with both: %+v, want 100 of 250 made", made)
	}
	taken := NextGoal(Totals{Taken: Count{230_000, true}})
	if *taken != (Goal{Taken, 230_000, 300_000, ""}) {
		t.Errorf("only taken: %+v, want 230,000 of 300,000 taken, past the last badge", taken)
	}
}
