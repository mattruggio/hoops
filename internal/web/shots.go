package web

import (
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mattruggio/hoops/internal/stats"
	"github.com/mattruggio/hoops/internal/store"
	"github.com/mattruggio/hoops/internal/web/views"
)

const (
	daysPerPage = 30
	maxCount    = 10_000
	dateLayout  = "2006-01-02"
	timeLayout  = "15:04"
)

// listShots pages through all of the user's entries by day, or with ?player=ID those
// of one player, who may be someone else's that they follow.
func (s *Server) listShots(w http.ResponseWriter, r *http.Request, u *store.User) {
	players, err := s.db.Players(r.Context(), u.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	l := views.ShotList{Location: u.Location(), Page: 1}
	if id := r.URL.Query().Get("player"); id != "" {
		if l.Player = findPlayer(players, id); l.Player == nil {
			n, err := strconv.ParseInt(id, 10, 64)
			if err != nil {
				s.notFound(w, r)
				return
			}
			card, err := s.db.VisiblePlayer(r.Context(), u.ID, n)
			if err != nil {
				s.fail(w, r, err)
				return
			}
			l.Player, l.ReadOnly = &store.Player{ID: card.ID, Name: card.Handle()}, true
		}
	}
	if n, err := strconv.Atoi(r.URL.Query().Get("page")); err == nil && n > 1 && n < 1_000_000 {
		l.Page = n
	}
	page := views.Page{Title: "All entries", Nav: "home"}
	var playerID int64
	if l.Player != nil {
		playerID = l.Player.ID
	}
	if l.ReadOnly {
		page.Nav = "players"
	} else {
		page.PlayerID = playerID
	}
	var shots []store.ShotLog
	if l.Player != nil {
		shots, err = s.db.PlayerShots(r.Context(), playerID)
	} else {
		shots, err = s.db.AllShots(r.Context(), u.ID)
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	days := stats.Days(shots, u.Location())
	start := min((l.Page-1)*daysPerPage, len(days))
	end := min(start+daysPerPage, len(days))
	l.Days, l.More = days[start:end], end < len(days)
	s.page(w, r, http.StatusOK, page, views.Shots(l))
}

// newShot starts from the current date and time where the user is.
func (s *Server) newShot(w http.ResponseWriter, r *http.Request, u *store.User) {
	now := s.now().In(u.Location())
	f := views.ShotForm{PlayerID: r.URL.Query().Get("player"), Date: now.Format(dateLayout), Time: now.Format(timeLayout)}
	s.shotPage(w, r, http.StatusOK, u, f)
}

func (s *Server) editShot(w http.ResponseWriter, r *http.Request, u *store.User) {
	l, err := s.shotFromPath(r, u)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	at := l.TakenAt.In(u.Location())
	f := views.ShotForm{
		ID: l.ID, PlayerID: strconv.FormatInt(l.PlayerID, 10),
		Date: at.Format(dateLayout), Time: at.Format(timeLayout),
		Makes: countText(l.Makes), Pushups: countText(l.Pushups), Note: l.Note,
	}
	if l.WallSitSeconds != nil {
		if minutes := *l.WallSitSeconds / 60; minutes > 0 {
			f.WallSitMin = strconv.Itoa(minutes)
		}
		f.WallSitSec = strconv.Itoa(*l.WallSitSeconds % 60)
	}
	if n := l.WorkoutSeconds; n != nil {
		if *n >= 3600 {
			f.WorkoutHour = strconv.Itoa(*n / 3600)
		}
		if *n >= 60 {
			f.WorkoutMin = strconv.Itoa(*n / 60 % 60)
		}
		f.WorkoutSec = strconv.Itoa(*n % 60)
	}
	s.shotPage(w, r, http.StatusOK, u, f)
}

func (s *Server) shotPage(w http.ResponseWriter, r *http.Request, status int, u *store.User, f views.ShotForm) {
	players, err := s.db.Players(r.Context(), u.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if len(players) == 0 {
		redirect(w, r, "/players/new", views.Flash{Notice: "Add a player first, then log their workouts."})
		return
	}
	f.Players, f.TimeZone = players, u.TimeZone
	page := views.Page{Title: "Log entry", Nav: "log"}
	if f.ID != 0 {
		page.Title = "Edit entry"
	}
	if p := findPlayer(players, f.PlayerID); p != nil {
		page.PlayerID = p.ID
	}
	s.page(w, r, status, page, views.ShotEntry(f))
}

func (s *Server) createShot(w http.ResponseWriter, r *http.Request, u *store.User) {
	s.saveShot(w, r, u, nil)
}

func (s *Server) updateShot(w http.ResponseWriter, r *http.Request, u *store.User) {
	l, err := s.shotFromPath(r, u)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.saveShot(w, r, u, &l)
}

// saveShot creates an entry, or updates the existing one.
func (s *Server) saveShot(w http.ResponseWriter, r *http.Request, u *store.User, existing *store.ShotLog) {
	players, err := s.db.Players(r.Context(), u.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	f := views.ShotForm{
		PlayerID: r.PostFormValue("player_id"),
		Date:     r.PostFormValue("date"),
		Time:     r.PostFormValue("time"),
		Makes:    strings.TrimSpace(r.PostFormValue("makes")),
		Pushups:  strings.TrimSpace(r.PostFormValue("pushups")),
		// Browsers send line breaks as two characters but count them as one.
		Note:        strings.TrimSpace(strings.ReplaceAll(r.PostFormValue("note"), "\r\n", "\n")),
		WallSitMin:  strings.TrimSpace(r.PostFormValue("wall_sit_min")),
		WallSitSec:  strings.TrimSpace(r.PostFormValue("wall_sit_sec")),
		WorkoutHour: strings.TrimSpace(r.PostFormValue("workout_hour")),
		WorkoutMin:  strings.TrimSpace(r.PostFormValue("workout_min")),
		WorkoutSec:  strings.TrimSpace(r.PostFormValue("workout_sec")),
		Errors:      views.Errors{},
	}
	var l store.ShotLog
	if existing != nil {
		f.ID, l.ID = existing.ID, existing.ID
	}

	player := findPlayer(players, f.PlayerID)
	if player == nil {
		f.Errors["player_id"] = "Choose a player."
	} else {
		l.PlayerID = player.ID
	}
	if l.TakenAt, err = s.takenAt(f.Date, f.Time, u.Location(), existing); err != nil {
		f.Errors["date"] = "Enter a date and time."
	} else if l.TakenAt.Year() < 2000 || l.TakenAt.After(s.now().Add(5*time.Minute)) {
		f.Errors["date"] = "Enter a date that has already happened."
	}
	var ok bool
	if l.Makes, ok = parseCount(f.Makes); !ok {
		f.Errors["makes"] = "Use a number from 0 to 10,000, or leave it blank."
	}
	if l.Pushups, ok = parseCount(f.Pushups); !ok {
		f.Errors["pushups"] = "Use a number from 0 to 10,000, or leave it blank."
	}
	if l.WallSitSeconds, ok = parseDuration(f.WallSitMin, f.WallSitSec); !ok {
		f.Errors["wall_sit"] = "Use whole minutes and seconds, or leave them blank."
	}
	if l.WorkoutSeconds, ok = parseDuration(f.WorkoutHour, f.WorkoutMin, f.WorkoutSec); !ok {
		f.Errors["workout"] = "Use whole hours, minutes, and seconds, or leave them blank."
	}
	if l.Note = f.Note; utf8.RuneCountInString(l.Note) > views.NoteMax || !validText(l.Note) {
		f.Errors["note"] = "Use at most 500 characters."
	}
	if f.Makes+f.Pushups+f.WallSitMin+f.WallSitSec+f.WorkoutHour+f.WorkoutMin+f.WorkoutSec == "" {
		f.Errors["makes"] = "Enter at least one number."
	}
	if len(f.Errors) > 0 {
		s.shotPage(w, r, http.StatusUnprocessableEntity, u, f)
		return
	}

	notice := "Entry saved."
	if existing == nil {
		notice = "Logged " + views.Counts(l) + " for " + player.Name + "."
		err = s.db.CreateShot(r.Context(), u.ID, l)
	} else {
		err = s.db.UpdateShot(r.Context(), u.ID, l)
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if existing == nil {
		notice += " " + s.cheer(r, u, l)
	}
	redirect(w, r, views.PlayerPath(l.PlayerID), views.Flash{Notice: notice})
}

// cheer is some encouragement for the entry just logged.
func (s *Server) cheer(r *http.Request, u *store.User, added store.ShotLog) string {
	shots, err := s.db.AllShots(r.Context(), u.ID)
	if err != nil {
		// The entry is saved, so this is not worth failing over.
		slog.Error("web: cheer", "err", err)
		return ""
	}
	shots = slices.DeleteFunc(shots, func(l store.ShotLog) bool { return l.PlayerID != added.PlayerID })
	return views.Cheer(stats.FeatsOf(shots, added, s.now().In(u.Location())))
}

// parseCount reads an optional number. Blank is nil: not logged.
func parseCount(s string) (n *int, ok bool) {
	if s == "" {
		return nil, true
	}
	v, err := strconv.Atoi(s)
	if err != nil || v < 0 || v > maxCount {
		return nil, false
	}
	return &v, true
}

// parseDuration reads optional numbers, such as hours, minutes, and seconds,
// as seconds. The last is seconds and each one before it is worth 60 times
// more. Any may be blank or go past 59, so 90 minutes is fine too.
func parseDuration(parts ...string) (total *int, ok bool) {
	sum, logged := 0, false
	for _, part := range parts {
		n, ok := parseCount(part)
		if !ok {
			return nil, false
		}
		sum *= 60
		if n != nil {
			sum, logged = sum+*n, true
		}
	}
	if !logged {
		return nil, true
	}
	return &sum, true
}

func countText(n *int) string {
	if n == nil {
		return ""
	}
	return strconv.Itoa(*n)
}

// takenAt reads the form's local date and time as a moment. When an edit
// leaves them alone, the original moment is kept: when clocks go back, the
// same local time happens twice and only the original knows which it was.
func (s *Server) takenAt(date, clock string, loc *time.Location, existing *store.ShotLog) (time.Time, error) {
	if existing != nil {
		if at := existing.TakenAt.In(loc); at.Format(dateLayout) == date && at.Format(timeLayout) == clock {
			return existing.TakenAt, nil
		}
	}
	return time.ParseInLocation(dateLayout+" "+timeLayout, date+" "+clock, loc)
}

func (s *Server) deleteShot(w http.ResponseWriter, r *http.Request, u *store.User) {
	l, err := s.shotFromPath(r, u)
	if err == nil {
		err = s.db.DeleteShot(r.Context(), u.ID, l.ID)
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	redirect(w, r, views.PlayerPath(l.PlayerID), views.Flash{Notice: "Entry deleted."})
}

func (s *Server) shotFromPath(r *http.Request, u *store.User) (store.ShotLog, error) {
	id, err := pathID(r)
	if err != nil {
		return store.ShotLog{}, err
	}
	return s.db.Shot(r.Context(), u.ID, id)
}

func findPlayer(players []store.Player, id string) *store.Player {
	for i := range players {
		if strconv.FormatInt(players[i].ID, 10) == id {
			return &players[i]
		}
	}
	return nil
}
