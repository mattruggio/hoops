// Package web is the HTTP side of the app: server-rendered pages, with Turbo
// and a few Stimulus controllers on top. Forms POST and get a 303 when they
// succeed or the form again with a 422 when they do not.
package web

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/a-h/templ"

	"github.com/mattruggio/hoops/internal/store"
	"github.com/mattruggio/hoops/internal/web/views"
)

const (
	flashCookie   = "hoops_flash"
	maxFormBytes  = 64 << 10
	maxPhotoBytes = 15 << 20
)

type Server struct {
	db      *store.Store
	assets  *assets
	handler http.Handler
	now     func() time.Time
}

func New(db *store.Store) (*Server, error) {
	a, err := loadAssets()
	if err != nil {
		return nil, err
	}
	s := &Server{db: db, assets: a, now: time.Now}

	loginLimit := &rateLimit{max: 10, window: time.Minute, path: "/login", alert: "Too many attempts. Wait a minute and try again."}
	signupLimit := &rateLimit{max: 20, window: time.Hour, path: "/signup", alert: "Too many sign-ups from here. Try again in an hour."}
	followLimit := &rateLimit{max: 30, window: time.Hour, path: "/find", alert: "That's a lot of requests. Try again in an hour."}
	findLimit := &rateLimit{max: 60, window: time.Hour, path: "/find", alert: "That's a lot of searches. Try again in an hour."}
	contactLimit := &rateLimit{max: 10, window: time.Hour, path: "/contact", alert: "That's a lot of messages. Try again in an hour."}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.home)
	mux.HandleFunc("GET /signup", s.signupForm)
	mux.HandleFunc("POST /signup", signupLimit.wrap(s.signup))
	mux.HandleFunc("GET /login", s.loginForm)
	mux.HandleFunc("POST /login", loginLimit.wrap(s.login))
	mux.HandleFunc("POST /logout", s.logout)
	mux.HandleFunc("GET /about", s.about)
	mux.HandleFunc("GET /privacy", s.privacy)
	mux.HandleFunc("GET /contact", s.contactForm)
	mux.HandleFunc("POST /contact", contactLimit.wrap(s.contact))

	signedIn := func(pattern string, h userHandler) { mux.HandleFunc(pattern, s.requireUser(h)) }
	signedIn("GET /players", s.players)
	signedIn("GET /find", findLimit.wrapSearch(s.find))
	signedIn("GET /players/new", s.newPlayer)
	signedIn("POST /players", s.createPlayer)
	signedIn("GET /players/{id}", s.playerDashboard)
	signedIn("GET /players/{id}/badges", s.badges)
	signedIn("GET /players/{id}/edit", s.editPlayer)
	signedIn("POST /players/{id}", s.updatePlayer)
	signedIn("POST /players/{id}/delete", s.deletePlayer)
	mux.HandleFunc("POST /players/{id}/follow", followLimit.wrap(s.requireUser(s.requestFollow)))
	signedIn("POST /players/{id}/unfollow", s.unfollow)
	signedIn("POST /players/{id}/followers/{follower}/approve", s.approveFollower)
	signedIn("POST /players/{id}/followers/{follower}/delete", s.removeFollower)
	mux.Handle("GET /leaderboard", http.RedirectHandler("/players", http.StatusMovedPermanently)) // its old address
	signedIn("GET /shots", s.listShots)
	signedIn("GET /shots/new", s.newShot)
	signedIn("POST /shots", s.createShot)
	signedIn("GET /shots/{id}/edit", s.editShot)
	signedIn("POST /shots/{id}", s.updateShot)
	signedIn("POST /shots/{id}/delete", s.deleteShot)
	signedIn("GET /account", s.account)
	signedIn("POST /account", s.updateProfile)
	signedIn("POST /account/avatar", s.updateAvatar)
	signedIn("POST /account/avatar/delete", s.deleteAvatar)
	signedIn("POST /account/password", s.updatePassword)
	signedIn("POST /account/delete", s.deleteAccount)
	signedIn("POST /players/{id}/avatar", s.updatePlayerAvatar)
	signedIn("POST /players/{id}/avatar/delete", s.deletePlayerAvatar)
	signedIn("GET /avatars/users/{id}", s.userAvatar)
	signedIn("GET /avatars/players/{id}", s.playerAvatar)
	signedIn("GET /messages", s.requireStaff(s.inbox))
	signedIn("POST /messages/{id}/delete", s.requireStaff(s.deleteMessage))
	mux.HandleFunc("/", s.notFound)

	// Rejects form posts from other sites; the SameSite cookie is the second
	// line of defense.
	pages := http.NewCrossOriginProtection().Handler(limitBody(s.loadUser(mux)))
	s.handler = logRequests(s.securityHeaders(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/up" {
			w.Write([]byte("ok\n"))
			return
		}
		if !a.serve(w, r) {
			pages.ServeHTTP(w, r)
		}
	})))
	return s, nil
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.handler.ServeHTTP(w, r) }

func (s *Server) securityHeaders(next http.Handler) http.Handler {
	// Turbo and the charts set styles from script, hence unsafe-inline there.
	policy := "default-src 'self'; script-src 'self' " + s.assets.importMapHash +
		"; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'"
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", policy)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		next.ServeHTTP(w, r)
	})
}

func limitBody(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		limit := int64(maxFormBytes)
		if strings.HasSuffix(r.URL.Path, "/avatar") {
			limit = maxPhotoBytes
		}
		r.Body = http.MaxBytesReader(w, r.Body, limit)
		next.ServeHTTP(w, r)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		slog.Info("request", "method", r.Method, "path", r.URL.Path, "status", rec.status, "ms", time.Since(start).Milliseconds())
	})
}

// page renders a full page around body.
func (s *Server) page(w http.ResponseWriter, r *http.Request, status int, p views.Page, body templ.Component) {
	if u := currentUser(r); u != nil {
		p.User = u
	}
	p.Assets = s.assets.views
	p.Flash = takeFlash(w, r)
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "private, no-cache")
	w.WriteHeader(status)
	if err := views.Layout(p).Render(templ.WithChildren(r.Context(), body), w); err != nil && !errors.Is(err, context.Canceled) {
		slog.Error("web: render", "path", r.URL.Path, "err", err)
	}
}

func (s *Server) notFound(w http.ResponseWriter, r *http.Request) {
	s.page(w, r, http.StatusNotFound, views.Page{Title: "Not found"}, views.Message("Out of bounds", "That page doesn't exist, or it isn't yours to see."))
}

// fail answers a request whose store call or similar returned err.
func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, store.ErrNotFound) {
		s.notFound(w, r)
		return
	}
	slog.Error("web: request failed", "method", r.Method, "path", r.URL.Path, "err", err)
	s.page(w, r, http.StatusInternalServerError, views.Page{Title: "Error"}, views.Message("Airball", "Something went wrong on our end. Please try again."))
}

// pathID reads the {id} in the route, answering ErrNotFound for nonsense.
func pathID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return 0, store.ErrNotFound
	}
	return id, nil
}

// redirect sends a 303 with a message for the next page to show.
func redirect(w http.ResponseWriter, r *http.Request, to string, f views.Flash) {
	if f != (views.Flash{}) {
		raw, _ := json.Marshal(f)
		setCookie(w, r, flashCookie, base64.RawURLEncoding.EncodeToString(raw), 60)
	}
	http.Redirect(w, r, to, http.StatusSeeOther)
}

func takeFlash(w http.ResponseWriter, r *http.Request) views.Flash {
	var f views.Flash
	c, err := r.Cookie(flashCookie)
	if err != nil {
		return f
	}
	setCookie(w, r, flashCookie, "", -1)
	if raw, err := base64.RawURLEncoding.DecodeString(c.Value); err == nil {
		json.Unmarshal(raw, &f)
	}
	return f
}

func setCookie(w http.ResponseWriter, r *http.Request, name, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name: name, Value: value, Path: "/", MaxAge: maxAge,
		HttpOnly: true, SameSite: http.SameSiteLaxMode,
		Secure: r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https",
	})
}
