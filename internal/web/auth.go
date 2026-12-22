package web

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"

	"github.com/mattruggio/hoops/internal/store"
	"github.com/mattruggio/hoops/internal/web/views"
)

const (
	sessionCookie = "hoops_session"
	sessionLength = 365 * 24 * time.Hour
)

// bcryptCost is lowered by tests, which hash a lot of passwords.
var bcryptCost = 12

type userKey struct{}

// currentUser is the signed-in user, or nil.
func currentUser(r *http.Request) *store.User {
	u, _ := r.Context().Value(userKey{}).(*store.User)
	return u
}

func (s *Server) loadUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if token := sessionToken(r); token != nil {
			u, err := s.db.UserBySession(r.Context(), token)
			if err != nil && !errors.Is(err, store.ErrNotFound) {
				s.fail(w, r, err)
				return
			}
			if err == nil {
				r = r.WithContext(context.WithValue(r.Context(), userKey{}, &u))
			}
		}
		next.ServeHTTP(w, r)
	})
}

type userHandler func(w http.ResponseWriter, r *http.Request, u *store.User)

func (s *Server) requireUser(h userHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u := currentUser(r)
		if u == nil {
			login := "/login"
			if r.Method == http.MethodGet {
				login += "?next=" + url.QueryEscape(r.URL.RequestURI())
			}
			redirect(w, r, login, views.Flash{Alert: "Please log in first."})
			return
		}
		h(w, r, u)
	}
}

// sessionToken is the stored form (a hash) of the request's session cookie,
// or nil without one.
func sessionToken(r *http.Request) []byte {
	c, err := r.Cookie(sessionCookie)
	if err != nil || c.Value == "" {
		return nil
	}
	return hashToken(c.Value)
}

func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

func (s *Server) startSession(w http.ResponseWriter, r *http.Request, userID int64) error {
	raw := make([]byte, 32)
	rand.Read(raw)
	token := base64.RawURLEncoding.EncodeToString(raw)
	if err := s.db.CreateSession(r.Context(), userID, hashToken(token), time.Now().Add(sessionLength)); err != nil {
		return err
	}
	setCookie(w, r, sessionCookie, token, int(sessionLength.Seconds()))
	return nil
}

func (s *Server) signupForm(w http.ResponseWriter, r *http.Request) {
	s.signupPage(w, r, http.StatusOK, views.SignupForm{})
}

func (s *Server) signupPage(w http.ResponseWriter, r *http.Request, status int, f views.SignupForm) {
	s.page(w, r, status, views.Page{Title: "Sign up", Nav: "signup"}, views.Signup(f))
}

func (s *Server) signup(w http.ResponseWriter, r *http.Request) {
	password := r.PostFormValue("password")
	f := views.SignupForm{
		Username: strings.TrimSpace(r.PostFormValue("username")),
		TimeZone: r.PostFormValue("time_zone"),
		Errors:   views.Errors{},
	}
	checkUsername(f.Errors, f.Username)
	checkTimeZone(f.Errors, f.TimeZone)
	checkPassword(f.Errors, "password", password)
	if len(f.Errors) > 0 {
		s.signupPage(w, r, http.StatusUnprocessableEntity, f)
		return
	}
	digest, err := hashPassword(password)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	u, err := s.db.CreateUser(r.Context(), f.Username, digest, f.TimeZone)
	if errors.Is(err, store.ErrUsernameTaken) {
		f.Errors["username"] = usernameTaken
		s.signupPage(w, r, http.StatusUnprocessableEntity, f)
		return
	}
	if err == nil {
		err = s.startSession(w, r, u.ID)
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	redirect(w, r, "/players/new", views.Flash{Notice: "Welcome, " + u.Username + "! Add your first player."})
}

func (s *Server) loginForm(w http.ResponseWriter, r *http.Request) {
	s.loginPage(w, r, http.StatusOK, views.LoginForm{Next: localPath(r.URL.Query().Get("next"), "/")})
}

func (s *Server) loginPage(w http.ResponseWriter, r *http.Request, status int, f views.LoginForm) {
	s.page(w, r, status, views.Page{Title: "Log in", Nav: "login"}, views.Login(f))
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	username := strings.TrimSpace(r.PostFormValue("username"))
	next := localPath(r.PostFormValue("next"), "/")
	u, err := s.db.UserByUsername(r.Context(), username)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		s.fail(w, r, err)
		return
	}
	digest := u.PasswordDigest
	if err != nil {
		digest = decoyDigest()
	}
	if !passwordMatches(digest, r.PostFormValue("password")) || err != nil {
		s.loginPage(w, r, http.StatusUnprocessableEntity, views.LoginForm{Username: username, Next: next, Error: "Wrong username or password."})
		return
	}
	if err := s.startSession(w, r, u.ID); err != nil {
		s.fail(w, r, err)
		return
	}
	redirect(w, r, next, views.Flash{})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if token := sessionToken(r); token != nil {
		if err := s.db.DeleteSession(r.Context(), token); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	setCookie(w, r, sessionCookie, "", -1)
	redirect(w, r, "/", views.Flash{Notice: "You're logged out."})
}

const usernameTaken = "That username is taken."

// usernamePattern is GitHub's rule: no hyphen at either end or doubled.
var usernamePattern = regexp.MustCompile(`^` + views.UsernamePattern + `$`)

func checkUsername(errs views.Errors, username string) {
	if len(username) > views.UsernameMax || !usernamePattern.MatchString(username) {
		errs["username"] = "Use up to 30 letters and numbers, with single hyphens between them."
	}
}

func checkTimeZone(errs views.Errors, zone string) {
	// LoadLocation gives these two a meaning of its own.
	if _, err := time.LoadLocation(zone); err != nil || zone == "" || zone == "Local" {
		errs["time_zone"] = "Pick a time zone."
	}
}

func checkPassword(errs views.Errors, field, password string) {
	switch {
	case utf8.RuneCountInString(password) < 8:
		errs[field] = "Use at least 8 characters."
	case len(password) > 72: // bcrypt's limit
		errs[field] = "Use at most 72 characters."
	}
}

// hashPassword uses bcrypt, which salts each hash itself.
func hashPassword(password string) (string, error) {
	digest, err := bcrypt.GenerateFromPassword([]byte(password), bcryptCost)
	return string(digest), err
}

func passwordMatches(digest, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(digest), []byte(password)) == nil
}

// decoyDigest makes logging in as nobody take as long as a wrong password,
// so timing does not reveal which usernames exist.
var decoyDigest = sync.OnceValue(func() string {
	digest, err := hashPassword(rand.Text())
	if err != nil {
		panic(err)
	}
	return digest
})

// localPath is a path a form asked to go to next, or the fallback if it
// could lead to another site.
func localPath(path, fallback string) string {
	u, err := url.Parse(path)
	if err != nil || u.Scheme != "" || u.Host != "" || !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") || strings.Contains(path, `\`) {
		return fallback
	}
	return path
}
