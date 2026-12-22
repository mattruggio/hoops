package web

import (
	"net/http"
	"time"

	"github.com/mattruggio/hoops/internal/stats"
	"github.com/mattruggio/hoops/internal/store"
	"github.com/mattruggio/hoops/internal/web/views"
)

// home is the all-players dashboard, or the welcome page for visitors.
func (s *Server) home(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	if u == nil {
		now := s.now().UTC()
		shots := exampleShots(now)
		goal := stats.NextGoal(stats.ByPlayer(shots, stats.AllTime, now)[0])
		s.page(w, r, http.StatusOK, views.Page{Title: "Every shot counts", Nav: "home"}, views.Welcome(stats.Summarize(shots, stats.Month, now), goal, stats.Badges(shots, now)))
		return
	}
	players, err := s.db.Players(r.Context(), u.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.dashboard(w, r, u, players, nil)
}

// exampleShots is a made-up month of getting better, with rest days.
func exampleShots(now time.Time) []store.ShotLog {
	var shots []store.ShotLog
	for day := range 30 {
		if day%4 == 2 {
			continue
		}
		makes := 30 + day*3 + day*13%19
		shots = append(shots, store.ShotLog{TakenAt: now.AddDate(0, 0, day-29), Makes: &makes})
	}
	return shots
}
