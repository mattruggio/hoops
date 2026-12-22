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
	q := r.URL.Query()
	b := views.Board{Board: store.Made, Range: stats.ParseRange(q.Get("range"))}
	if q.Get("board") == string(store.Taken) {
		b.Board = store.Taken
	}
	now := s.now().UTC()
	u := currentUser(r)
	f := store.LeaderFilter{Limit: leaderLimit}
	if u != nil {
		b.UserID, now = u.ID, now.In(u.Location())
		if q.Get("who") == "following" {
			b.Following, f.FollowedBy = true, u.ID
		}
	}
	f.Since = b.Range.Since(now)
	var err error
	if b.Leaders, err = s.db.Leaders(r.Context(), b.Board, f); err != nil {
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
