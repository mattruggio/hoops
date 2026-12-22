package web

import (
	"net/http"

	"github.com/mattruggio/hoops/internal/stats"
	"github.com/mattruggio/hoops/internal/store"
	"github.com/mattruggio/hoops/internal/web/views"
)

const (
	leaderLimit = 100
	// minPercentTaken keeps a lucky 1 for 1 off the top of the percentage
	// board.
	minPercentTaken = 50
)

// leaderboard is public. Visitors get UTC days and no photos: many players
// are kids, so their pictures are only for people with an account.
func (s *Server) leaderboard(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	b := views.Board{Board: store.Made, Range: stats.ParseRange(q.Get("range")), MinTaken: 1}
	switch board := store.LeaderBoard(q.Get("board")); board {
	case store.Taken:
		b.Board = board
	case store.Percent:
		b.Board, b.MinTaken = board, minPercentTaken
	}
	now := s.now().UTC()
	u := currentUser(r)
	f := store.LeaderFilter{MinTaken: b.MinTaken, Limit: leaderLimit}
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
