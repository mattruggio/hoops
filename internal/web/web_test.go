package web

import (
	"bytes"
	"context"
	"crypto/rand"
	"fmt"
	"image"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"

	"github.com/mattruggio/hoops/internal/pgtest"
	"github.com/mattruggio/hoops/internal/store"
)

func TestMain(m *testing.M) {
	bcryptCost = bcrypt.MinCost
	os.Exit(pgtest.Main(m, func(ctx context.Context, url string) error {
		db, err := store.Open(ctx, url)
		if err != nil {
			return err
		}
		defer db.Close()
		return db.Migrate(ctx)
	}))
}

// app is a running server with its own database.
type app struct {
	t    *testing.T
	url  string
	srv  *Server
	conn *pgx.Conn
}

func newApp(t *testing.T) *app {
	t.Helper()
	ctx := context.Background()
	dbURL := pgtest.NewDB(t)
	db, err := store.Open(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	srv, err := New(db)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := pgx.Connect(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close(ctx) })
	ts := httptest.NewServer(srv)
	t.Cleanup(ts.Close)
	return &app{t, ts.URL, srv, conn}
}

// value reads one value straight from the database.
func value[T any](a *app, sql string, args ...any) T {
	a.t.Helper()
	var v T
	if err := a.conn.QueryRow(context.Background(), sql, args...).Scan(&v); err != nil {
		a.t.Fatalf("%s: %v", sql, err)
	}
	return v
}

// browser is one visitor with their own cookies.
type browser struct {
	a      *app
	client *http.Client
}

func (a *app) browser() *browser {
	jar, _ := cookiejar.New(nil)
	return &browser{a, &http.Client{Jar: jar}}
}

func (a *app) signup(username, zone string) *browser {
	a.t.Helper()
	b := a.browser()
	b.post("/signup", 200, "username", username, "password", "correct horse", "time_zone", zone)
	return b
}

// do sends the request, follows redirects, and checks the final status.
func (b *browser) do(req *http.Request, status int) string {
	b.a.t.Helper()
	res, err := b.client.Do(req)
	if err != nil {
		b.a.t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode != status {
		b.a.t.Fatalf("%s %s = %d, want %d", req.Method, req.URL.Path, res.StatusCode, status)
	}
	return string(body)
}

func (b *browser) get(path string, status int) string {
	b.a.t.Helper()
	req, _ := http.NewRequest("GET", b.a.url+path, nil)
	return b.do(req, status)
}

func (b *browser) post(path string, status int, fields ...string) string {
	b.a.t.Helper()
	form := url.Values{}
	for i := 0; i < len(fields); i += 2 {
		form.Set(fields[i], fields[i+1])
	}
	req, _ := http.NewRequest("POST", b.a.url+path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return b.do(req, status)
}

func (b *browser) addPlayer(name string) int64 {
	b.a.t.Helper()
	b.post("/players", 200, "name", name)
	return value[int64](b.a, "SELECT max(id) FROM players")
}

func (b *browser) logShots(player int64, date, clock string, makes, status int) string {
	b.a.t.Helper()
	return b.post("/shots", status, "player_id", fmt.Sprint(player), "date", date, "time", clock, "makes", fmt.Sprint(makes))
}

// text is a page's words without its markup.
func text(page string) string {
	return strings.Join(strings.Fields(regexp.MustCompile(`<[^>]*>`).ReplaceAllString(page, " ")), " ")
}

func contains(t *testing.T, body, want string) {
	t.Helper()
	if !strings.Contains(body, want) {
		t.Errorf("page is missing %q", want)
	}
}

func TestUsernames(t *testing.T) {
	a := newApp(t)
	a.signup("Matt-Ruggio", "UTC")
	try := func(username string) string {
		return a.browser().post("/signup", 422, "username", username, "password", "correct horse", "time_zone", "UTC")
	}
	contains(t, try("matt-ruggio"), usernameTaken)
	for _, bad := range []string{"", "-matt", "matt-", "_matt", "ma--tt", "ma-_tt", "matt r", "matt@example.com", "mátt", strings.Repeat("a", 31)} {
		contains(t, try(bad), "single hyphens or underscores")
	}
	a.signup("matt_r", "UTC")
	a.signup("a", "UTC")
	other := a.signup(strings.Repeat("a", 30), "UTC")
	contains(t, other.post("/account", 422, "username", "MATT-RUGGIO", "time_zone", "UTC"), usernameTaken)
	contains(t, other.post("/account", 200, "username", strings.Repeat("A", 30), "time_zone", "UTC"), "Profile saved.")

	b := a.browser()
	contains(t, b.post("/login", 200, "username", "MATT-ruggio", "password", "correct horse"), "Build your roster")
}

func TestPasswordsAndSessions(t *testing.T) {
	a := newApp(t)
	phone := a.signup("matt", "UTC")
	a.signup("nay", "UTC")
	digests := value[[]string](a, "SELECT array_agg(password_digest) FROM users")
	if !strings.HasPrefix(digests[0], "$2a$") || digests[0] == digests[1] {
		t.Errorf("digests %q are not separately salted bcrypt hashes", digests)
	}

	laptop := a.browser()
	laptop.post("/login", 422, "username", "matt", "password", "wrong horse")
	laptop.post("/login", 422, "username", "nobody", "password", "correct horse")
	laptop.post("/login", 200, "username", "matt", "password", "correct horse")

	phone.post("/account/password", 422, "current_password", "wrong horse", "new_password", "battery staple")
	phone.post("/account/password", 422, "current_password", "correct horse", "new_password", "short")
	phone.post("/account/password", 200, "current_password", "correct horse", "new_password", "battery staple")
	contains(t, phone.get("/account", 200), "Delete account")
	contains(t, laptop.get("/account", 200), "Please log in first.")
	a.browser().post("/login", 422, "username", "matt", "password", "correct horse")

	stolen := phone.client.Jar.Cookies(mustURL(a.url))
	phone.post("/logout", 200)
	phone.client.Jar.SetCookies(mustURL(a.url), stolen)
	contains(t, phone.get("/account", 200), "Please log in first.")
}

func mustURL(s string) *url.URL {
	u, err := url.Parse(s)
	if err != nil {
		panic(err)
	}
	return u
}

func TestShotTimesFollowTheUsersZone(t *testing.T) {
	a := newApp(t)
	b := a.signup("matt", "America/Chicago")
	id := b.addPlayer("Jayson")

	a.srv.now = func() time.Time { return time.Date(2026, 11, 2, 3, 30, 0, 0, time.UTC) }
	form := b.get("/shots/new", 200)
	contains(t, form, `value="2026-11-01"`)
	contains(t, form, `value="21:30"`)

	b.logShots(id, "2026-10-31", "18:05", 22, 200)
	stored := value[time.Time](a, "SELECT taken_at FROM shot_logs")
	if want := time.Date(2026, 10, 31, 23, 5, 0, 0, time.UTC); !stored.Equal(want) {
		t.Errorf("stored %v, want %v", stored.UTC(), want)
	}
	contains(t, text(b.get("/shots", 200)), "Sat, Oct 31, 2026 Jayson · 6:05 PM")
	b.post("/account", 200, "username", "matt", "time_zone", "Asia/Tokyo")
	contains(t, text(b.get("/shots", 200)), "Sun, Nov 1, 2026 Jayson · 8:05 AM")
	b.post("/account", 200, "username", "matt", "time_zone", "America/Chicago")

	// 1:30 AM happens twice on Nov 1. Editing the count must not move the
	// entry from the second to the first.
	second := time.Date(2026, 11, 1, 7, 30, 0, 0, time.UTC)
	if _, err := a.conn.Exec(context.Background(), "UPDATE shot_logs SET taken_at = $1", second); err != nil {
		t.Fatal(err)
	}
	shot := value[int64](a, "SELECT id FROM shot_logs")
	b.post(fmt.Sprintf("/shots/%d", shot), 200, "player_id", fmt.Sprint(id), "date", "2026-11-01", "time", "01:30", "makes", "23")
	if got := value[time.Time](a, "SELECT taken_at FROM shot_logs WHERE makes = 23"); !got.Equal(second) {
		t.Errorf("edit moved the entry to %v, want %v", got.UTC(), second)
	}
}

func TestShotValidation(t *testing.T) {
	a := newApp(t)
	b := a.signup("matt", "UTC")
	contains(t, b.get("/shots/new", 200), "Add a player first")
	id := b.addPlayer("Jayson")
	contains(t, b.logShots(id, "2026-01-05", "10:00", -1, 422), "Use a number from 0")
	for makes, problem := range map[string]string{"": "Enter at least one number.", "ten": "Use a number from 0"} {
		contains(t, b.post("/shots", 422, "player_id", fmt.Sprint(id), "date", "2026-01-05", "time", "10:00", "makes", makes), problem)
	}
	contains(t, b.logShots(id, "2999-01-05", "10:00", 5, 422), "already happened")
	contains(t, b.logShots(id, "01/05/2026", "10:00", 5, 422), "date and time")
	contains(t, b.logShots(id+1, "2026-01-05", "10:00", 5, 422), "Choose a player")
	if n := value[int](a, "SELECT count(*) FROM shot_logs"); n != 0 {
		t.Errorf("%d invalid entries were saved", n)
	}
}

func TestShotsTakenAreGone(t *testing.T) {
	a := newApp(t)
	a.srv.now = func() time.Time { return time.Date(2026, 1, 6, 12, 0, 0, 0, time.UTC) }
	b := a.signup("matt", "UTC")
	id := b.addPlayer("Jayson")
	b.logShots(id, "2026-01-05", "10:00", 21, 200)
	first := value[int64](a, "SELECT id FROM shot_logs")

	// Old entries that only had shots taken are left without any number.
	if _, err := a.conn.Exec(context.Background(), "ALTER TABLE shot_logs DROP CONSTRAINT shot_logs_logged_check"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.conn.Exec(context.Background(), "INSERT INTO shot_logs (player_id, taken_at) VALUES ($1, '2026-01-04 10:00Z')", id); err != nil {
		t.Fatal(err)
	}
	contains(t, b.get("/shots", 200), "No makes logged")

	paths := []string{"/", fmt.Sprintf("/players/%d", id), fmt.Sprintf("/players/%d/badges", id), "/shots", "/shots/new", fmt.Sprintf("/shots/%d/edit", first), "/players", "/players?board=taken", "/find"}
	for _, path := range paths {
		if page := b.get(path, 200); regexp.MustCompile(`(?i)\btaken\b|attempts`).MatchString(page) {
			t.Errorf("%s still shows shots taken", path)
		}
	}

	// Reps, not perfection: no page of theirs shows a percentage.
	for _, path := range paths {
		if page := b.get(path, 200); strings.Contains(page, "FG%") || regexp.MustCompile(`\d%<`).MatchString(page) {
			t.Errorf("%s shows a percentage", path)
		}
	}
}

func TestEntriesRollUpByDay(t *testing.T) {
	a := newApp(t)
	a.srv.now = func() time.Time { return time.Date(2026, 6, 10, 12, 0, 0, 0, time.UTC) }
	b := a.signup("matt", "America/Chicago")
	id, other := b.addPlayer("Jayson"), b.addPlayer("Ada")
	b.logShots(id, "2026-05-20", "08:00", 130, 200)
	b.logShots(id, "2026-05-20", "23:30", 210, 200) // the next day in UTC
	b.logShots(other, "2026-05-20", "09:00", 1000, 200)
	b.logShots(id, "2026-05-21", "09:00", 77, 200)

	// Fill the rest of the first page with single days, so that a page holding
	// 30 entries instead of 30 days would cut May 20 short.
	if _, err := a.conn.Exec(context.Background(), `
		INSERT INTO shot_logs (player_id, taken_at, makes)
		SELECT $1, '2026-05-19 17:00Z'::timestamptz - n * interval '1 day', 1 FROM generate_series(0, 28) n`, id); err != nil {
		t.Fatal(err)
	}
	player := fmt.Sprintf("/players/%d", id)
	list := fmt.Sprintf("/shots?player=%d", id)
	for _, path := range []string{player, list} {
		page := text(b.get(path, 200))
		contains(t, page, "Wed, May 20, 2026 2 entries 340 made 11:30 PM 210 made Edit 8:00 AM 130 made Edit")
		contains(t, page, "Thu, May 21, 2026 9:00 AM 77 made Edit")
	}
	contains(t, text(b.get("/shots", 200)), "Wed, May 20, 2026 Ada, Jayson · 3 entries 1,340 made Jayson 11:30 PM 210 made Edit Ada 9:00 AM 1,000 made")

	first, second := text(b.get(list, 200)), text(b.get(list+"&page=2", 200))
	if !strings.Contains(first, "Apr 22, 2026") || strings.Contains(first, "Apr 21, 2026") || !strings.Contains(first, "Older") {
		t.Error("the first page does not end after 30 days")
	}
	if !strings.Contains(second, "Apr 21, 2026") || strings.Contains(second, "Older") {
		t.Error("the second page does not hold the last day")
	}
	contains(t, b.get(list+"&page=99", 200), "No entries here.")
}

func TestExtras(t *testing.T) {
	a := newApp(t)
	a.srv.now = func() time.Time { return time.Date(2026, 1, 6, 12, 0, 0, 0, time.UTC) }
	b := a.signup("matt", "UTC")
	id := b.addPlayer("Jayson")
	log := func(status int, fields ...string) string {
		t.Helper()
		return b.post("/shots", status, append([]string{"player_id", fmt.Sprint(id), "date", "2026-01-05", "time", "10:00"}, fields...)...)
	}
	last := func() string {
		return value[string](a, "SELECT concat_ws('|', coalesce(makes::text, 'null'), coalesce(pushups::text, 'null'), coalesce(dribble_seconds::text, 'null'), note) FROM shot_logs ORDER BY id DESC LIMIT 1")
	}

	for _, tc := range []struct {
		fields       []string
		stored, says string
	}{
		{[]string{"pushups", "30"}, "null|30|null|", "Logged 30 push-ups for Jayson."},
		{[]string{"pushups", "0", "wall_sit_min", "2"}, "null|0|120|", "0 push-ups, 2:00 wall sit"},
		{[]string{"wall_sit_sec", "90"}, "null|null|90|", "1:30 wall sit"},
		{[]string{"makes", "21", "wall_sit_min", "1", "wall_sit_sec", "5", "note", " Left hand\r\n<b>only</b> "}, "21|null|65|Left hand\n<b>only</b>", "Logged 21 made, 1:05 wall sit"},
	} {
		page := log(200, tc.fields...)
		if got := last(); got != tc.stored {
			t.Errorf("%v stored %q, want %q", tc.fields, got, tc.stored)
		}
		contains(t, page, tc.says)
	}
	page := b.get("/shots", 200)
	contains(t, page, "&lt;b&gt;only&lt;/b&gt;")
	contains(t, page, "<strong>0</strong> push-ups")
	contains(t, page, "<strong>2:00</strong> wall sits")
	contains(t, b.get(fmt.Sprintf("/players/%d/badges", id), 200), "Day One")
	contains(t, b.get("/players?board=pushups", 200), `<strong class="entry-score">30</strong>`)
	contains(t, b.get("/players?board=wallsits", 200), `<strong class="entry-score">4:35</strong>`)
	contains(t, b.get("/", 200), "21 made · 30 push-ups · 4:35 wall sits")

	a.srv.now = func() time.Time { return time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC) }
	contains(t, b.get("/players?board=pushups", 200), `/players?board=pushups&amp;range=all">See all time`)
	contains(t, b.get("/players?board=pushups&range=all", 200), "Jayson")

	entry := fmt.Sprintf("/shots/%d", value[int64](a, "SELECT max(id) FROM shot_logs"))
	form := b.get(entry+"/edit", 200)
	contains(t, form, "Left hand")
	for name, value := range map[string]string{"wall_sit_min": "1", "wall_sit_sec": "5"} {
		if !regexp.MustCompile(`<input name="` + name + `"[^>]* value="` + value + `"`).MatchString(form) {
			t.Errorf("the edit form does not show %s as %s", name, value)
		}
	}

	log(200, "pushups", "1", "note", strings.Repeat("é", 500))
	contains(t, log(422, "pushups", "1", "note", strings.Repeat("é", 501)), "at most 500 characters")
	contains(t, log(422, "note", "Rest day"), "Enter at least one number.")
	contains(t, log(422, "pushups", "-1"), "Use a number from 0")
	contains(t, log(422, "wall_sit_min", "1.5"), "whole minutes and seconds")
}

func TestWorkoutTime(t *testing.T) {
	a := newApp(t)
	a.srv.now = func() time.Time { return time.Date(2026, 1, 20, 12, 0, 0, 0, time.UTC) }
	b, fan := a.signup("matt", "UTC"), a.signup("fan", "UTC")
	id, other := b.addPlayer("Jayson"), b.addPlayer("Ada")
	player := fmt.Sprintf("/players/%d", id)
	log := func(status int, player int64, date string, fields ...string) string {
		t.Helper()
		return b.post("/shots", status, append([]string{"player_id", fmt.Sprint(player), "date", date, "time", "10:00"}, fields...)...)
	}
	last := func() string {
		return value[string](a, "SELECT coalesce(workout_seconds::text, 'null') FROM shot_logs ORDER BY updated_at DESC, id DESC LIMIT 1")
	}

	contains(t, log(200, id, "2026-01-18", "workout_hour", "1", "workout_min", "5", "workout_sec", "9"), "Logged 1:05:09 workout for Jayson.")
	if got := last(); got != "3909" {
		t.Errorf("1:05:09 is stored as %s seconds, want 3909", got)
	}
	log(200, id, "2026-01-19", "makes", "40", "workout_min", "90")
	log(200, id, "2026-01-19", "makes", "10", "workout_sec", "30")
	log(200, other, "2026-01-19", "makes", "500")
	if got := last(); got != "null" {
		t.Errorf("time left blank is stored as %s, want null", got)
	}
	log(200, id, "2026-01-10", "workout_hour", "1")
	contains(t, log(422, id, "2026-01-19", "workout_hour", "1.5"), "whole hours, minutes, and seconds")
	contains(t, log(422, id, "2026-01-19", "workout_min", "-5"), "whole hours, minutes, and seconds")

	// The last 7 days hold three of the entries, and the 7 before them one.
	contains(t, text(b.get(player+"?range=7d", 200)), "Workout time 2:35:39 ▲ 1:35:39 vs prior")
	contains(t, text(b.get("/?range=7d", 200)), "Workout time 2:35:39 from 3 of 4 entries ▲ 1:35:39 vs prior")
	contains(t, text(b.get("/", 200)), "Workout time 3:35:39 from 4 of 5 entries Streak")
	contains(t, text(b.get("/shots", 200)), "Ada, Jayson · 3 entries 550 made 1:30:30 workout")
	contains(t, text(b.get("/", 200)), "Jayson 50 made · 3:35:39 workout")
	if page := b.get(fmt.Sprintf("/players/%d", other), 200); strings.Contains(page, "Workout time") {
		t.Error("a player who never logged time has a total for it")
	}
	board := b.get("/players?board=time", 200)
	if got := names(board); got != "[Jayson Ada]" {
		t.Errorf("ranked by time: %s, want Jayson first", got)
	}
	contains(t, board, `<strong class="entry-score">3:35:39</strong>`)

	fan.post(player+"/follow", 200)
	fanID := value[int64](a, "SELECT id FROM users WHERE username = 'fan'")
	b.post(fmt.Sprintf("%s/followers/%d/approve", player, fanID), 200)
	contains(t, text(fan.get(player, 200)), "Workout time 3:35:39")
	contains(t, text(fan.get("/find", 200)), "50 made · 3:35:39 workout")

	log(200, other, "2025-06-01", "workout_hour", "100")
	contains(t, b.get(fmt.Sprintf("/players/%d?range=all", other), 200), `<strong class="long">100:00:00</strong>`)

	entry := fmt.Sprintf("/shots/%d", value[int64](a, "SELECT min(id) FROM shot_logs"))
	form := b.get(entry+"/edit", 200)
	for name, value := range map[string]string{"workout_hour": "1", "workout_min": "5", "workout_sec": "9"} {
		if !regexp.MustCompile(`<input name="` + name + `"[^>]* value="` + value + `"`).MatchString(form) {
			t.Errorf("the edit form does not show %s as %s", name, value)
		}
	}
	edit := []string{"player_id", fmt.Sprint(id), "date", "2026-01-18", "time", "10:00", "makes", "7"}
	b.post(entry, 200, append(edit, "workout_min", "45")...)
	if got := last(); got != "2700" {
		t.Errorf("45 minutes is stored as %s seconds, want 2700", got)
	}
	b.post(entry, 200, edit...)
	if got := last(); got != "null" {
		t.Errorf("time cleared from an entry is stored as %s, want null", got)
	}
}

func TestLoggingIsCelebrated(t *testing.T) {
	a := newApp(t)
	a.srv.now = func() time.Time { return time.Date(2026, 1, 6, 12, 0, 0, 0, time.UTC) }
	b := a.signup("matt", "UTC")
	id := b.addPlayer("Jayson")
	big := b.addPlayer("Somebody else")
	b.logShots(big, "2026-01-04", "10:00", 900, 200)

	page := b.logShots(id, "2026-01-05", "10:00", 40, 200)
	contains(t, page, "New badge: Day One!")
	contains(t, page, "Next up: 100 made")
	contains(t, b.logShots(id, "2026-01-06", "10:00", 10, 200), "2 days in a row.")
	contains(t, b.logShots(id, "2026-01-06", "11:00", 35, 200), "New personal best: 45 made in a day!")
	page = b.logShots(id, "2026-01-03", "10:00", 15, 200)
	contains(t, page, "New badge: Century Club!")
	contains(t, page, "Earns the Finding Rhythm badge")
	contains(t, page, "Next up: 250 made")
}

func TestHomepage(t *testing.T) {
	a := newApp(t)
	page := a.browser().get("/", 200)
	contains(t, page, "Every shot counts.")
	contains(t, page, `href="/signup"`)
	contains(t, a.signup("matt", "UTC").get("/", 200), "Build your roster")
}

func TestContact(t *testing.T) {
	a := newApp(t)
	send := func(fields ...string) string {
		status := 200
		if fields[1] == "" || !strings.Contains(fields[3], "@") || fields[5] == "" {
			status = 422
		}
		return a.browser().post("/contact", status, fields...)
	}
	contains(t, send("name", "Pat", "email", "pat@example.com", "message", "Love it <b>!"), contactThanks)
	contains(t, send("name", "", "email", "pat@example.com", "message", "Hi"), "Enter your name")
	contains(t, send("name", "Pat", "email", "nope", "message", "Hi"), "address we can reply to")
	contains(t, send("name", "Pat", "email", "pat@example.com", "message", ""), "Write a message")
	contains(t, send("name", "Bot", "email", "bot@example.com", "message", "Spam", "website", "spam.example"), contactThanks)
	if got := value[string](a, "SELECT string_agg(name || ' ' || email, ',') FROM contact_messages"); got != "Pat pat@example.com" {
		t.Errorf("saved %s, want only Pat's message", got)
	}

	id := value[int64](a, "SELECT id FROM contact_messages")
	staff, other := a.signup("matt", "America/Chicago"), a.signup("nay", "UTC")
	if _, err := a.conn.Exec(context.Background(), "UPDATE users SET staff = true WHERE username = 'matt'"); err != nil {
		t.Fatal(err)
	}
	remove := fmt.Sprintf("/messages/%d/delete", id)
	other.get("/messages", 404)
	other.post(remove, 404)
	contains(t, a.browser().get("/messages", 200), "Please log in first.")
	contains(t, staff.get("/account", 200), `href="/messages"`)
	contains(t, staff.get("/messages", 200), "Love it &lt;b&gt;!")
	contains(t, staff.post(remove, 200), "All caught up.")
}

func TestPublicPages(t *testing.T) {
	b := newApp(t).browser()
	contains(t, b.get("/about", 200), "my son")
	contains(t, b.get("/privacy", 200), "Privacy policy")
	home := b.get("/", 200)
	for _, path := range []string{"/about", "/contact", "/privacy"} {
		contains(t, home, `href="`+path+`"`)
	}
}

func TestPlayerNamesAreUniquePerUser(t *testing.T) {
	a := newApp(t)
	b := a.signup("matt", "UTC")
	b.addPlayer("Jayson")
	contains(t, b.post("/players", 422, "name", "JAYSON"), playerExists)
	dee := b.addPlayer("Dee")
	contains(t, b.post(fmt.Sprintf("/players/%d", dee), 422, "name", "Jayson"), playerExists)
	b.post(fmt.Sprintf("/players/%d", dee), 200, "name", "DEE")
	a.signup("nay", "UTC").addPlayer("Jayson")
}

func TestPlayerNameRules(t *testing.T) {
	a := newApp(t)
	b := a.signup("matt", "UTC")
	for _, bad := range []string{"", "-dee", "dee_", "d--ee", "d-_e", "dee!", "coach/dee", "José", strings.Repeat("a", 31)} {
		b.post("/players", 422, "name", bad)
	}
	for typed, want := range map[string]string{" Maya  Rose ": "Maya-Rose", "j_dub-3": "j_dub-3", strings.Repeat("a", 30): strings.Repeat("a", 30)} {
		id := b.addPlayer(typed)
		if got := value[string](a, "SELECT name FROM players WHERE id = $1", id); got != want {
			t.Errorf("%q became %q, want %q", typed, got, want)
		}
	}
}

func TestTeams(t *testing.T) {
	a := newApp(t)
	b := a.signup("matt", "UTC")
	page := b.post("/players", 200, "name", "Jayson", "teams", " Team A,Team  B,, team a , Team C")
	for _, team := range []string{"<li>Team A</li>", "<li>Team B</li>", "<li>Team C</li>"} {
		contains(t, page, team)
	}
	teams := func() string { return strings.Join(value[[]string](a, "SELECT teams FROM players"), "|") }
	if got := teams(); got != "Team A|Team B|Team C" {
		t.Errorf("stored %s", got)
	}
	id := value[int64](a, "SELECT id FROM players")
	contains(t, b.get(fmt.Sprintf("/players/%d/edit", id), 200), `value="Team A, Team B, Team C"`)
	b.post(fmt.Sprintf("/players/%d", id), 422, "name", "Jayson", "teams", strings.Repeat("x", 41))
	b.post(fmt.Sprintf("/players/%d", id), 200, "name", "Jayson", "teams", "")
	if got := teams(); got != "" {
		t.Errorf("after clearing stored %s", got)
	}
}

func TestUsersCannotTouchEachOthersData(t *testing.T) {
	a := newApp(t)
	owner, intruder := a.signup("owner", "UTC"), a.signup("intruder", "UTC")
	mine := intruder.addPlayer("Mine")
	theirs := owner.addPlayer("Theirs")
	owner.logShots(theirs, "2026-01-05", "10:00", 5, 200)
	shot := value[int64](a, "SELECT id FROM shot_logs")

	player, entry := fmt.Sprintf("/players/%d", theirs), fmt.Sprintf("/shots/%d", shot)
	intruder.get(player, 404)
	intruder.get(player+"/badges", 404)
	intruder.get(player+"/edit", 404)
	intruder.post(player, 404, "name", "Hacked")
	intruder.post(player+"/delete", 404)
	intruder.post(player+"/avatar", 404)
	intruder.post(player+"/avatar/delete", 404)
	intruder.get(entry+"/edit", 404)
	intruder.get(fmt.Sprintf("/shots?player=%d", theirs), 404)
	intruder.post(entry, 404, "player_id", fmt.Sprint(mine), "date", "2026-01-05", "time", "10:00", "makes", "99")
	intruder.post(entry+"/delete", 404)
	intruder.logShots(theirs, "2026-01-05", "10:00", 0, 422)

	// Nor can an owner hand an entry to someone else's player.
	owner.post(entry, 422, "player_id", fmt.Sprint(mine), "date", "2026-01-05", "time", "10:00", "makes", "6")
	if n := value[int](a, "SELECT count(*) FROM shot_logs l JOIN players p ON p.id = l.player_id WHERE p.name = 'Theirs' AND makes = 5"); n != 1 {
		t.Error("the owner's entry changed")
	}
	contains(t, a.browser().get(player, 200), "Please log in first.")
}

// names lists the players in the page's rows, in order. Rows link to a player
// only if the viewer may see their progress; previews are marked with a ?.
func names(page string) string {
	var found []string
	for _, m := range regexp.MustCompile(`(?s)<li[^>]*>(<a href="/players/\d+[^"]*">|<div class="preview">).*?<strong><span class="owner">[\w-]+/</span>(\w+)`).FindAllStringSubmatch(page, -1) {
		if strings.HasPrefix(m[1], "<div") {
			m[2] += "?"
		}
		found = append(found, m[2])
	}
	return fmt.Sprint(found)
}

func TestFollowingTakesApproval(t *testing.T) {
	a := newApp(t)
	a.srv.now = func() time.Time { return time.Date(2026, 1, 6, 12, 0, 0, 0, time.UTC) }
	owner, fan := a.signup("Coach-Nay", "UTC"), a.signup("fan", "UTC")
	owner.post("/players", 200, "name", "Star", "teams", "Secret Squad")
	star := value[int64](a, "SELECT id FROM players")
	photo := regexp.MustCompile(`/avatars/players/\d+\?v=\w+`).FindString(owner.upload(fmt.Sprintf("/players/%d/avatar", star), testPhoto(t), 200))
	other := owner.addPlayer("Other")
	owner.post("/shots", 200, "player_id", fmt.Sprint(star), "date", "2026-01-05", "time", "10:17", "makes", "21", "pushups", "30", "wall_sit_sec", "90", "note", "Felt good")
	mine := fan.addPlayer("Mine")
	fan.logShots(mine, "2026-01-05", "10:00", 10, 200)
	fanID := value[int64](a, "SELECT id FROM users WHERE username = 'fan'")
	profile := fmt.Sprintf("/players/%d", star)
	follower := fmt.Sprintf("%s/followers/%d", profile, fanID)

	seesNothing := func(when string) {
		t.Helper()
		fan.get(profile, 404)
		fan.get(profile+"/badges", 404)
		fan.get(fmt.Sprintf("/shots?player=%d", star), 404)
		if got := names(fan.get("/players", 200)); got != "[Mine]" {
			t.Errorf("%s, the players page shows %s", when, got)
		}
		fan.get(photo, 404)
		search := fan.get("/find?q=star", 200)
		if got := names(search); got != "[Star?]" {
			t.Errorf("%s, search shows %s, want only the name", when, got)
		}
		for _, page := range []string{search, fan.get("/find", 200)} {
			if strings.Contains(page, "/avatars/") {
				t.Errorf("%s, a list shows Star's photo", when)
			}
		}
		if strings.Contains(fan.get("/", 200), "Star") {
			t.Errorf("%s, the dashboard shows Star", when)
		}
	}

	seesNothing("before asking")
	fan.post(follower+"/approve", 404) // no approving oneself
	owner.post(follower+"/approve", 404)
	contains(t, fan.post(profile+"/follow", 200, "back", "/find?q=star"), "Cancel request")
	fan.post(profile+"/follow", 200) // twice is harmless
	fan.post(follower+"/approve", 404)
	seesNothing("after asking")

	page := owner.get("/find", 200)
	contains(t, page, "wants to follow Star")
	contains(t, page, `<b class="unread">1<`)
	owner.post(follower+"/approve", 200)
	if strings.Contains(owner.get("/", 200), `class="unread"`) {
		t.Error("an answered request is still counted")
	}
	page = fan.get(profile, 200)
	for _, want := range []string{"Star", "Coach-Nay", "Shots made per day", "Avg made on logged days", "Shots made per calendar day", "<dt>Last 12 months</dt><dd><strong>10.5</strong>", "Next up: 100 made", "Unfollow", photo} {
		contains(t, page, want)
	}
	fan.get(photo, 200)
	contains(t, fan.get("/find", 200), photo)
	all := fan.get(fmt.Sprintf("/shots?player=%d", star), 200)
	contains(t, all, "Coach-Nay/Star")
	for _, page := range []string{page, all} {
		for _, want := range []string{"10:17 AM", "<strong>30</strong> push-ups", "<strong>1:30</strong> wall sits", "Felt good"} {
			contains(t, page, want)
		}
		for _, private := range []string{"Secret Squad", "/edit", "Log entry"} {
			if strings.Contains(page, private) {
				t.Errorf("followers see %q", private)
			}
		}
	}
	for _, path := range []string{"/", "/find"} {
		contains(t, fan.get(path, 200), "21 made · 30 push-ups · 1:30 wall sits")
	}
	fan.get(profile+"/badges", 200)
	fan.get(profile+"/edit", 404)
	if got := names(fan.get("/players", 200)); got != "[Star Mine]" {
		t.Errorf("the players page shows %s", got)
	}
	fan.get(fmt.Sprintf("/players/%d", other), 404) // approval is for one player

	contains(t, owner.get(profile, 200), "1 follower<")
	contains(t, owner.get(profile+"/edit", 200), "Remove fan")
	contains(t, owner.post(follower+"/delete", 200, "back", profile+"/edit"), "Nobody follows this player.")
	seesNothing("after being removed")

	fan.post(profile+"/follow", 200)
	owner.post(follower+"/delete", 200)
	owner.post(follower+"/delete", 404)
	seesNothing("after being declined")

	fan.post(fmt.Sprintf("/players/%d/follow", mine), 404)
	fan.post(profile+"/follow", 200)
	owner.post(follower+"/approve", 200)
	fan.post(profile+"/unfollow", 200)
	seesNothing("after unfollowing")
}

func TestOldFollowsNeedApproval(t *testing.T) {
	a := newApp(t)
	owner, fan := a.signup("owner", "UTC"), a.signup("fan", "UTC")
	star := owner.addPlayer("Star")
	// A follow from before approvals existed has no approved_at.
	if _, err := a.conn.Exec(context.Background(), "INSERT INTO follows (user_id, player_id) SELECT id, $1 FROM users WHERE username = 'fan'", star); err != nil {
		t.Fatal(err)
	}
	fan.get(fmt.Sprintf("/players/%d", star), 404)
	contains(t, owner.get("/find", 200), "wants to follow Star")
}

func TestPlayerSearch(t *testing.T) {
	a := newApp(t)
	b, other := a.signup("matt", "UTC"), a.signup("Coach-Nay", "UTC")
	b.addPlayer("Zed")
	other.addPlayer("Maya")
	other.addPlayer("Dee")
	for query, want := range map[string]string{
		"MAY":        "[Maya?]",
		"coach-n":    "[Dee? Maya?]",
		"zed":        "[Zed]",
		"nay/de":     "[Dee?]",
		"matt/dee":   "[]",
		"%25%25":     "[]",
		"%00%00":     "[]",
		"e":          "[]", // too short, so nobody can browse everyone
		"%3Cb%3Exyz": "[]",
	} {
		page := b.get("/find?q="+query, 200)
		if got := names(page); got != want {
			t.Errorf("searching %s finds %s, want %s", query, got, want)
		}
		if strings.Contains(page, "<b>x") {
			t.Error("the query is not escaped")
		}
	}
	for _, path := range []string{"/find?q=maya", "/players"} {
		contains(t, a.browser().get(path, 200), "Please log in first.")
	}
}

func TestPlayersAreRanked(t *testing.T) {
	a := newApp(t)
	a.srv.now = func() time.Time { return time.Date(2026, 6, 10, 12, 0, 0, 0, time.UTC) }
	b := a.signup("matt", "UTC")
	steady, hot, idle := b.addPlayer("Steady"), b.addPlayer("Hot"), b.addPlayer("Idle")
	b.logShots(steady, "2026-06-09", "10:00", 40, 200)
	b.logShots(steady, "2025-12-01", "10:00", 400, 200)
	b.logShots(hot, "2026-06-09", "10:00", 48, 200)
	b.post("/shots", 200, "player_id", fmt.Sprint(idle), "date", "2026-06-09", "time", "10:00", "pushups", "44")
	for path, want := range map[string]string{
		"/players":               "[Hot Steady Idle]",
		"/players?range=all":     "[Steady Hot Idle]",
		"/players?board=pushups": "[Idle Hot Steady]",
	} {
		if got := names(b.get(path, 200)); got != want {
			t.Errorf("%s ranks %s, want %s", path, got, want)
		}
	}
}

func TestLoggingInReturnsToThePage(t *testing.T) {
	a := newApp(t)
	player := fmt.Sprintf("/players/%d", a.signup("matt", "UTC").addPlayer("Jayson"))
	next := `name="next" value="` + player + `"`
	visitor := a.browser()
	contains(t, visitor.get(player, 200), next)
	contains(t, visitor.post("/login", 422, "username", "matt", "password", "wrong horse", "next", player), next)
	contains(t, visitor.post("/login", 200, "username", "matt", "password", "correct horse", "next", player), "Edit player")
}

func TestLocalPath(t *testing.T) {
	for path, want := range map[string]string{
		"/find?q=a": "/find?q=a", "": "/x", "players": "/x", "//evil.example": "/x",
		`/\evil.example`: "/x", "/\t/evil.example": "/x", "https://evil.example": "/x", "javascript:alert(1)": "/x",
	} {
		if got := localPath(path, "/x"); got != want {
			t.Errorf("localPath(%q) = %q, want %q", path, got, want)
		}
	}
}

func TestDeleteAccountErasesEverything(t *testing.T) {
	a := newApp(t)
	b := a.signup("matt", "UTC")
	b.logShots(b.addPlayer("Jayson"), "2026-01-05", "10:00", 5, 200)
	a.signup("nay", "UTC").addPlayer("Kept")

	b.post("/account/delete", 422, "delete_password", "wrong horse")
	b.post("/account/delete", 200, "delete_password", "correct horse")
	left := value[string](a, `SELECT concat_ws(',', (SELECT count(*) FROM users), (SELECT count(*) FROM sessions),
		(SELECT count(*) FROM players), (SELECT count(*) FROM shot_logs))`)
	if left != "1,1,1,0" {
		t.Errorf("users,sessions,players,shots left = %s, want 1,1,1,0", left)
	}
	contains(t, b.get("/account", 200), "Please log in first.")
}

// upload posts a file to a photo form.
func (b *browser) upload(path string, content []byte, status int) string {
	b.a.t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, _ := form.CreateFormFile("avatar", "me.png")
	part.Write(content)
	form.Close()
	req, _ := http.NewRequest("POST", b.a.url+path, &body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	return b.do(req, status)
}

func testPhoto(t *testing.T) []byte {
	t.Helper()
	// Noise, so the file is bigger than ordinary forms may be.
	m := image.NewRGBA(image.Rect(0, 0, 300, 200))
	rand.Read(m.Pix)
	var photo bytes.Buffer
	if err := png.Encode(&photo, m); err != nil {
		t.Fatal(err)
	}
	return photo.Bytes()
}

func TestUserPhoto(t *testing.T) {
	a := newApp(t)
	b := a.signup("matt", "UTC")
	contains(t, b.upload("/account/avatar", []byte("not a photo"), 422), "JPEG, PNG, or WebP image.")
	src := regexp.MustCompile(`/avatars/users/\d+\?v=\w+`).FindString(b.upload("/account/avatar", testPhoto(t), 200))
	if src == "" {
		t.Fatal("the account page does not show the photo")
	}
	if _, format, err := image.DecodeConfig(strings.NewReader(b.get(src, 200))); err != nil || format != "jpeg" {
		t.Errorf("served photo is %q (%v), want a jpeg", format, err)
	}
	a.signup("nay", "UTC").get(src, 404)
	b.post("/account/avatar/delete", 200)
	b.get(src, 404)
}

func TestPlayerPhoto(t *testing.T) {
	a := newApp(t)
	b, other := a.signup("matt", "UTC"), a.signup("nay", "UTC")
	id := b.addPlayer("Jayson")
	player := fmt.Sprintf("/players/%d", id)
	contains(t, b.upload(player+"/avatar", []byte("not a photo"), 422), "JPEG, PNG, or WebP image.")
	src := regexp.MustCompile(`/avatars/players/\d+\?v=\w+`).FindString(b.upload(player+"/avatar", testPhoto(t), 200))
	if src == "" {
		t.Fatal("the player page does not show the photo")
	}
	other.get(src, 404)
	contains(t, a.browser().get(src, 200), "Please log in first.")
	contains(t, b.post(player, 200, "name", "Jayson"), src) // saving the profile keeps it
	b.get(src, 200)
	b.post(player+"/avatar/delete", 200)
	b.get(src, 404)
}

func TestCrossSitePostsAreRejected(t *testing.T) {
	a := newApp(t)
	b := a.signup("matt", "UTC")
	req, _ := http.NewRequest("POST", a.url+"/logout", nil)
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	b.do(req, 403)
	contains(t, b.get("/account", 200), "Delete account")
}

func TestLoginIsRateLimited(t *testing.T) {
	a := newApp(t)
	b := a.browser()
	for range 10 {
		b.post("/login", 422, "username", "matt", "password", "guess")
	}
	contains(t, b.post("/login", 200, "username", "matt", "password", "guess"), "Too many attempts.")
}

func TestPlayerSearchIsRateLimited(t *testing.T) {
	a := newApp(t)
	b, other := a.signup("matt", "UTC"), a.signup("fan", "UTC")
	other.addPlayer("Maya")
	for range 60 {
		b.get("/find?q=maya", 200)
	}
	page := b.get("/find?q=maya", 200)
	contains(t, page, "a lot of searches")
	if got := names(page); got != "[]" {
		t.Errorf("searching past the limit still finds %s", got)
	}
	if page = b.get("/find", 200); strings.Contains(page, "a lot of searches") {
		t.Error("the page without a search is limited too")
	}
	contains(t, other.get("/find?q=maya", 200), "Maya")
}
