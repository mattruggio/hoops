package web

import (
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/mattruggio/hoops/internal/stats"
	"github.com/mattruggio/hoops/internal/store"
	"github.com/mattruggio/hoops/internal/web/views"
)

const recentShots = 10

func (s *Server) playerDashboard(w http.ResponseWriter, r *http.Request, u *store.User) {
	players, player, err := s.playerFromPath(r, u)
	if errors.Is(err, store.ErrNotFound) {
		s.profile(w, r, u) // not theirs, but they may follow it
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.dashboard(w, r, u, players, player)
}

// dashboard shows one player, or all of the user's players together.
func (s *Server) dashboard(w http.ResponseWriter, r *http.Request, u *store.User, players []store.Player, player *store.Player) {
	shots, err := s.db.AllShots(r.Context(), u.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	now := s.now().In(u.Location())
	rng := stats.ParseRange(r.URL.Query().Get("range"))
	d := views.DashboardData{Players: players, Player: player, Location: u.Location(), ByPlayer: stats.ByPlayer(shots, rng, now)}
	page := views.Page{Title: "Dashboard", Nav: "home"}
	if player != nil {
		page.Title, page.PlayerID = player.Name, player.ID
		var own []store.ShotLog
		for _, l := range shots {
			if l.PlayerID == player.ID {
				own = append(own, l)
			}
		}
		shots = own
		d.Goal = stats.NextGoal(stats.ByPlayer(shots, stats.AllTime, now)[player.ID])
		d.Badges = stats.Badges(shots, now)
	}
	d.Summary = stats.Summarize(shots, rng, now)
	if player != nil {
		d.Followers, err = s.db.PlayerFollowers(r.Context(), u.ID, player.ID)
	} else {
		d.Follows, err = s.db.Follows(r.Context(), u.ID)
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	for i := len(shots) - 1; i >= 0 && len(d.Recent) < recentShots; i-- {
		d.Recent = append(d.Recent, shots[i])
	}
	s.page(w, r, http.StatusOK, page, views.Dashboard(d))
}

// playerFromPath finds the {id} player among the user's own.
func (s *Server) playerFromPath(r *http.Request, u *store.User) ([]store.Player, *store.Player, error) {
	id, err := pathID(r)
	if err != nil {
		return nil, nil, err
	}
	players, err := s.db.Players(r.Context(), u.ID)
	if err != nil {
		return nil, nil, err
	}
	for i := range players {
		if players[i].ID == id {
			return players, &players[i], nil
		}
	}
	return nil, nil, store.ErrNotFound
}

func (s *Server) newPlayer(w http.ResponseWriter, r *http.Request, _ *store.User) {
	s.playerPage(w, r, http.StatusOK, store.Player{}, nil)
}

func (s *Server) editPlayer(w http.ResponseWriter, r *http.Request, u *store.User) {
	_, player, err := s.playerFromPath(r, u)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.playerPage(w, r, http.StatusOK, *player, nil)
}

func (s *Server) playerPage(w http.ResponseWriter, r *http.Request, status int, p store.Player, errs views.Errors) {
	title := "Edit player"
	if p.ID == 0 {
		title = "New player"
	}
	var followers []store.Follower
	if p.ID != 0 {
		var err error
		if followers, err = s.db.PlayerFollowers(r.Context(), currentUser(r).ID, p.ID); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	s.page(w, r, status, views.Page{Title: title, Nav: "home", PlayerID: p.ID}, views.PlayerForm(title, p, errs, followers))
}

func (s *Server) createPlayer(w http.ResponseWriter, r *http.Request, u *store.User) {
	p, errs := playerParams(r)
	if len(errs) > 0 {
		s.playerPage(w, r, http.StatusUnprocessableEntity, p, errs)
		return
	}
	id, err := s.db.CreatePlayer(r.Context(), u.ID, p)
	if errors.Is(err, store.ErrPlayerExists) {
		errs["name"] = playerExists
		s.playerPage(w, r, http.StatusUnprocessableEntity, p, errs)
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	redirect(w, r, views.PlayerPath(id), views.Flash{Notice: p.Name + " is on the roster."})
}

func (s *Server) updatePlayer(w http.ResponseWriter, r *http.Request, u *store.User) {
	_, player, err := s.playerFromPath(r, u)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	p, errs := playerParams(r)
	p.ID, p.AvatarVersion = player.ID, player.AvatarVersion
	if len(errs) > 0 {
		s.playerPage(w, r, http.StatusUnprocessableEntity, p, errs)
		return
	}
	err = s.db.UpdatePlayer(r.Context(), u.ID, p)
	if errors.Is(err, store.ErrPlayerExists) {
		errs["name"] = playerExists
		s.playerPage(w, r, http.StatusUnprocessableEntity, p, errs)
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	redirect(w, r, views.PlayerPath(p.ID), views.Flash{Notice: "Player saved."})
}

func (s *Server) deletePlayer(w http.ResponseWriter, r *http.Request, u *store.User) {
	id, err := pathID(r)
	if err == nil {
		err = s.db.DeletePlayer(r.Context(), u.ID, id)
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	redirect(w, r, "/", views.Flash{Notice: "Player deleted."})
}

const playerExists = "You already have a player with that name."

var numberPattern = regexp.MustCompile(`^[0-9]{0,2}$`)

func playerParams(r *http.Request) (store.Player, views.Errors) {
	p := store.Player{
		Name:   strings.Join(strings.Fields(r.PostFormValue("name")), " "),
		Number: strings.TrimSpace(r.PostFormValue("number")),
		Teams:  parseTeams(r.PostFormValue("teams")),
	}
	errs := views.Errors{}
	switch n := utf8.RuneCountInString(p.Name); {
	case n == 0:
		errs["name"] = "Every player needs a name."
	case n > 40 || !validText(p.Name):
		errs["name"] = "Use a name of at most 40 characters."
	}
	if !numberPattern.MatchString(p.Number) {
		errs["number"] = "Use one or two digits."
	}
	if len(p.Teams) > maxTeams {
		errs["teams"] = "Use at most 20 teams."
	}
	for _, t := range p.Teams {
		if utf8.RuneCountInString(t) > 40 || !validText(t) {
			errs["teams"] = "Use team names of at most 40 characters, with commas between them."
		}
	}
	return p, errs
}

const maxTeams = 20

// parseTeams splits names at commas, dropping blanks and repeats.
func parseTeams(s string) []string {
	teams := []string{} // not nil, which Postgres would take as NULL
	for name := range strings.SplitSeq(s, ",") {
		name = strings.Join(strings.Fields(name), " ")
		repeat := slices.ContainsFunc(teams, func(t string) bool { return strings.EqualFold(t, name) })
		if name != "" && !repeat {
			teams = append(teams, name)
		}
	}
	return teams
}

// validText reports whether Postgres can store the text.
func validText(s string) bool {
	return utf8.ValidString(s) && !strings.ContainsRune(s, 0)
}
