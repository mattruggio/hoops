package web

import (
	"net/http"

	"github.com/mattruggio/hoops/internal/stats"
	"github.com/mattruggio/hoops/internal/store"
	"github.com/mattruggio/hoops/internal/web/views"
)

const leaderLimit = 100

// leaderboard is public. Visitors get UTC days and no photos: many players
// are kids, so their pictures are only for people with an account.
func (s *Server) leaderboard(w http.ResponseWriter, r *http.Request) {
	b := views.Board{Board: store.Made, Range: stats.ParseRange(r.URL.Query().Get("range"))}
	now := s.now().UTC()
	u := currentUser(r)
	if u != nil {
		b.UserID, now = u.ID, now.In(u.Location())
	}
	if r.URL.Query().Get("board") == string(store.Taken) {
		b.Board = store.Taken
	}
	var err error
	b.Leaders, err = s.db.Leaders(r.Context(), b.Board, b.Range.Since(now), leaderLimit)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if u == nil {
		for i := range b.Leaders {
			b.Leaders[i].AvatarVersion, b.Leaders[i].UserAvatarVersion = "", ""
		}
	}
	s.page(w, r, http.StatusOK, views.Page{Title: "Leaderboard", Nav: "leaders"}, views.Leaderboard(b))
}
