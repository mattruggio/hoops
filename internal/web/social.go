package web

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/mattruggio/hoops/internal/stats"
	"github.com/mattruggio/hoops/internal/store"
	"github.com/mattruggio/hoops/internal/web/views"
)

const (
	searchLimit   = 50
	discoverLimit = 20
)

// players finds players to follow, and lists the ones already followed.
func (s *Server) players(w http.ResponseWriter, r *http.Request, u *store.User) {
	d := views.PlayersData{Query: strings.TrimSpace(r.URL.Query().Get("q")), UserID: u.ID, Path: r.URL.RequestURI()}
	if !validText(d.Query) {
		d.Query = ""
	}
	var err error
	if d.Query != "" {
		d.Results, err = s.db.SearchPlayers(r.Context(), u.ID, d.Query, searchLimit)
	} else {
		if d.Following, err = s.db.Following(r.Context(), u.ID); err == nil {
			d.Discover, err = s.db.Discover(r.Context(), u.ID, discoverLimit)
		}
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.page(w, r, http.StatusOK, views.Page{Title: "Players", Nav: "players"}, views.Players(d))
}

// profile shows someone else's shared player.
func (s *Server) profile(w http.ResponseWriter, r *http.Request, u *store.User) {
	id, err := pathID(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	d := views.ProfileData{Path: r.URL.RequestURI()}
	if d.Player, err = s.db.PlayerCard(r.Context(), u.ID, id); err != nil {
		s.fail(w, r, err)
		return
	}
	shots, err := s.db.PlayerShots(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	now := s.now().In(u.Location())
	d.Summary = stats.Summarize(shots, stats.ParseRange(r.URL.Query().Get("range")), now)
	d.Goal = stats.NextGoal(stats.ByPlayer(shots, stats.AllTime, now)[id])
	d.Badges = stats.Badges(shots, now.In(d.Player.OwnerLocation()))
	s.page(w, r, http.StatusOK, views.Page{Title: d.Player.Name, Nav: "players"}, views.Profile(d))
}

// badges lists everything a player has earned and could earn next, for
// anyone who may see the player.
func (s *Server) badges(w http.ResponseWriter, r *http.Request, u *store.User) {
	id, err := pathID(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	player, err := s.db.PlayerCard(r.Context(), u.ID, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	shots, err := s.db.PlayerShots(r.Context(), id)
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

func (s *Server) follow(w http.ResponseWriter, r *http.Request, u *store.User) {
	id, err := pathID(r)
	if err == nil {
		err = s.db.Follow(r.Context(), u.ID, id)
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	redirect(w, r, localPath(r.PostFormValue("back"), "/players"), views.Flash{})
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
	redirect(w, r, localPath(r.PostFormValue("back"), "/players"), views.Flash{})
}

// localPath is a path a form asked to go to next, or the fallback if it
// could lead to another site.
func localPath(path, fallback string) string {
	u, err := url.Parse(path)
	if err != nil || u.Scheme != "" || u.Host != "" || !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") || strings.Contains(path, `\`) {
		return fallback
	}
	return path
}
