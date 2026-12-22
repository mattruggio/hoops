package web

import (
	"errors"
	"net/http"
	"strings"

	"github.com/mattruggio/hoops/internal/store"
	"github.com/mattruggio/hoops/internal/web/views"
)

func (s *Server) account(w http.ResponseWriter, r *http.Request, u *store.User) {
	s.accountPage(w, r, http.StatusOK, u, views.AccountForm{Username: u.Username, TimeZone: u.TimeZone})
}

func (s *Server) accountPage(w http.ResponseWriter, r *http.Request, status int, u *store.User, f views.AccountForm) {
	s.page(w, r, status, views.Page{Title: "Account", Nav: "account"}, views.Account(u, f))
}

// accountErrors shows the account page again with what was wrong.
func (s *Server) accountErrors(w http.ResponseWriter, r *http.Request, u *store.User, errs views.Errors) {
	s.accountPage(w, r, http.StatusUnprocessableEntity, u, views.AccountForm{Username: u.Username, TimeZone: u.TimeZone, Errors: errs})
}

func (s *Server) updateProfile(w http.ResponseWriter, r *http.Request, u *store.User) {
	f := views.AccountForm{
		Username: strings.TrimSpace(r.PostFormValue("username")),
		TimeZone: r.PostFormValue("time_zone"),
		Errors:   views.Errors{},
	}
	checkName(f.Errors, "username", f.Username)
	checkTimeZone(f.Errors, f.TimeZone)
	if len(f.Errors) == 0 {
		err := s.db.UpdateProfile(r.Context(), u.ID, f.Username, f.TimeZone)
		if errors.Is(err, store.ErrUsernameTaken) {
			f.Errors["username"] = usernameTaken
		} else if err != nil {
			s.fail(w, r, err)
			return
		}
	}
	if len(f.Errors) > 0 {
		s.accountPage(w, r, http.StatusUnprocessableEntity, u, f)
		return
	}
	redirect(w, r, "/account", views.Flash{Notice: "Profile saved."})
}

func (s *Server) updatePassword(w http.ResponseWriter, r *http.Request, u *store.User) {
	errs := views.Errors{}
	password := r.PostFormValue("new_password")
	if !passwordMatches(u.PasswordDigest, r.PostFormValue("current_password")) {
		errs["current_password"] = "That isn't your current password."
	}
	checkPassword(errs, "new_password", password)
	if len(errs) > 0 {
		s.accountErrors(w, r, u, errs)
		return
	}
	digest, err := hashPassword(password)
	if err == nil {
		err = s.db.UpdatePassword(r.Context(), u.ID, digest, sessionToken(r))
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	redirect(w, r, "/account", views.Flash{Notice: "Password changed. Your other devices are logged out."})
}

func (s *Server) deleteAccount(w http.ResponseWriter, r *http.Request, u *store.User) {
	if !passwordMatches(u.PasswordDigest, r.PostFormValue("delete_password")) {
		s.accountErrors(w, r, u, views.Errors{"delete_password": "That isn't your password."})
		return
	}
	if err := s.db.DeleteUser(r.Context(), u.ID); err != nil {
		s.fail(w, r, err)
		return
	}
	setCookie(w, r, sessionCookie, "", -1)
	redirect(w, r, "/", views.Flash{Notice: "Your account and all of its data are gone."})
}
