package web

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/mattruggio/hoops/internal/stats"
	"github.com/mattruggio/hoops/internal/store"
	"github.com/mattruggio/hoops/internal/web/views"
)

const (
	leaderLimit = 100
	searchLimit = 30
	// minQuery makes people look for someone, rather than browse everyone.
	minQuery = 2
)

// find is where people find players to follow, and answer those who ask to
// follow theirs.
func (s *Server) find(w http.ResponseWriter, r *http.Request, u *store.User) {
	d := views.FindData{Query: strings.TrimSpace(r.URL.Query().Get("q")), UserID: u.ID, Path: r.URL.RequestURI()}
	if !validText(d.Query) {
		d.Query = ""
	}
	var err error
	switch {
	case d.Query == "":
		if d.Requests, err = s.db.FollowRequests(r.Context(), u.ID); err == nil {
			d.Follows, err = s.db.Follows(r.Context(), u.ID)
		}
		if err == nil {
			d.Totals, err = s.visibleTotals(r, u, stats.Month)
		}
	case utf8.RuneCountInString(d.Query) < minQuery:
		d.TooShort = true
	default:
		d.Results, err = s.db.SearchPlayers(r.Context(), u.ID, d.Query, searchLimit)
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.page(w, r, http.StatusOK, views.Page{Title: "Find players", Nav: "find"}, views.Find(d))
}

func (s *Server) requestFollow(w http.ResponseWriter, r *http.Request, u *store.User) {
	id, err := pathID(r)
	if err == nil {
		err = s.db.RequestFollow(r.Context(), u.ID, id)
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	redirect(w, r, localPath(r.PostFormValue("back"), "/find"), views.Flash{Notice: "Request sent. You'll see their full profile once it's approved."})
}

func (s *Server) unfollow(w http.ResponseWriter, r *http.Request, u *store.User) {
	id, err := pathID(r)
	if err == nil {
		err = s.db.Unfollow(r.Context(), u.ID, id)
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	redirect(w, r, localPath(r.PostFormValue("back"), "/find"), views.Flash{})
}

func (s *Server) approveFollower(w http.ResponseWriter, r *http.Request, u *store.User) {
	s.answerFollower(w, r, u, s.db.ApproveFollower, "Approved. They can see this player's profile now.")
}

// removeFollower declines a request or takes back an approval.
func (s *Server) removeFollower(w http.ResponseWriter, r *http.Request, u *store.User) {
	s.answerFollower(w, r, u, s.db.RemoveFollower, "Done. They can't see this player's profile.")
}

type followerAnswer func(ctx context.Context, ownerID, playerID, followerID int64) error

func (s *Server) answerFollower(w http.ResponseWriter, r *http.Request, u *store.User, answer followerAnswer, notice string) {
	id, err := pathID(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	follower, err := strconv.ParseInt(r.PathValue("follower"), 10, 64)
	if err != nil {
		s.notFound(w, r)
		return
	}
	if err := answer(r.Context(), u.ID, id, follower); err != nil {
		s.fail(w, r, err)
		return
	}
	redirect(w, r, localPath(r.PostFormValue("back"), "/find"), views.Flash{Notice: notice})
}

// profile shows someone else's player to an approved follower.
func (s *Server) profile(w http.ResponseWriter, r *http.Request, u *store.User) {
	player, shots, err := s.visiblePlayer(r, u)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	now := s.now().In(u.Location())
	recent := slices.Clone(shots[max(0, len(shots)-recentShots):])
	slices.Reverse(recent)
	s.page(w, r, http.StatusOK, views.Page{Title: player.Name, Nav: "players"}, views.Profile(views.ProfileData{
		Player:   player,
		Summary:  stats.Summarize(shots, stats.ParseRange(r.URL.Query().Get("range")), now),
		Goal:     stats.NextGoal(stats.ByPlayer(shots, stats.AllTime, now)[player.ID]),
		Badges:   stats.Badges(shots, now.In(player.OwnerLocation())),
		Recent:   recent,
		Location: u.Location(),
	}))
}

// badges lists everything a player has earned and could earn next.
func (s *Server) badges(w http.ResponseWriter, r *http.Request, u *store.User) {
	player, shots, err := s.visiblePlayer(r, u)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	page := views.Page{Title: player.Name + "'s badges", Nav: "players"}
	if player.UserID == u.ID {
		page.Nav, page.PlayerID = "home", player.ID
	}
	s.page(w, r, http.StatusOK, page, views.Badges(player, stats.Badges(shots, s.now().In(player.OwnerLocation()))))
}

// visiblePlayer finds the {id} player and their shots, if the user owns them
// or was approved to follow them.
func (s *Server) visiblePlayer(r *http.Request, u *store.User) (store.PlayerCard, []store.ShotLog, error) {
	id, err := pathID(r)
	if err != nil {
		return store.PlayerCard{}, nil, err
	}
	player, err := s.db.VisiblePlayer(r.Context(), u.ID, id)
	if err != nil {
		return player, nil, err
	}
	shots, err := s.db.PlayerShots(r.Context(), id)
	return player, shots, err
}

// visibleTotals adds up the range for each player the user owns or follows.
func (s *Server) visibleTotals(r *http.Request, u *store.User, rng stats.Range) (map[int64]stats.Totals, error) {
	sums, err := s.db.VisibleTotals(r.Context(), u.ID, rng.Since(s.now().In(u.Location())))
	return stats.FromStore(sums), err
}

// players ranks the user's own players with the ones they follow.
func (s *Server) players(w http.ResponseWriter, r *http.Request, u *store.User) {
	q := r.URL.Query()
	b := views.Board{Board: store.Made, Range: stats.ParseRange(q.Get("range")), UserID: u.ID, OnlyOwn: true}
	if board := store.LeaderBoard(q.Get("board")); board.Valid() {
		b.Board = board
	}
	var err error
	b.Leaders, err = s.db.Leaders(r.Context(), u.ID, b.Board, b.Range.Since(s.now().In(u.Location())), leaderLimit)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	for _, l := range b.Leaders {
		b.AnyLogged = b.AnyLogged || l.Total != nil
		b.OnlyOwn = b.OnlyOwn && l.UserID == u.ID
	}
	s.page(w, r, http.StatusOK, views.Page{Title: "Players", Nav: "players"}, views.Players(b))
}
