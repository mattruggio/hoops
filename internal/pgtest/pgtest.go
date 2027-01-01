// Package pgtest runs a throwaway PostgreSQL 17 (no Docker needed) for tests
// and local development. Tests share one server per package and each get a
// fresh database cloned from a template that already holds the schema.
package pgtest

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	embeddedpostgres "github.com/fergusstrange/embedded-postgres"
	"github.com/jackc/pgx/v5"
)

type Server struct {
	pg  *embeddedpostgres.EmbeddedPostgres // nil when the server is not ours to stop
	url string
}

// Start launches PostgreSQL 17 with its files under dir. Port 0 picks a free
// port. An existing data directory is reused, which is what local dev wants.
func Start(dir string, port uint32, logs io.Writer) (*Server, error) {
	if port == 0 {
		p, err := freePort()
		if err != nil {
			return nil, err
		}
		port = p
	}

	// Extracting the bundled binaries is slow, so do it once per version into
	// the user cache. The file lock keeps parallel test binaries from running
	// a half-extracted copy.
	cache, err := os.UserCacheDir()
	if err != nil {
		return nil, err
	}
	binaries := filepath.Join(cache, "hoops", "postgres-"+string(embeddedpostgres.V17))
	if err := os.MkdirAll(binaries, 0o755); err != nil {
		return nil, err
	}
	unlock, err := lock(filepath.Join(binaries, ".lock"))
	if err != nil {
		return nil, err
	}
	defer unlock()

	// embedded-postgres probes readiness with lib/pq, which rejects the
	// PGGSSENCMODE variable many macOS setups export for the pg gem.
	if v, ok := os.LookupEnv("PGGSSENCMODE"); ok {
		os.Unsetenv("PGGSSENCMODE")
		defer os.Setenv("PGGSSENCMODE", v)
	}
	pg := embeddedpostgres.NewDatabase(embeddedpostgres.DefaultConfig().
		Version(embeddedpostgres.V17).
		Port(port).
		Username("postgres").
		Password("postgres").
		Database("postgres").
		BinariesPath(binaries).
		RuntimePath(filepath.Join(dir, "runtime")).
		DataPath(filepath.Join(dir, "data")).
		Logger(logs).
		StartTimeout(2 * time.Minute))
	if err := pg.Start(); err != nil {
		return nil, fmt.Errorf("pgtest: start postgres: %w", err)
	}
	return &Server{pg: pg, url: fmt.Sprintf("postgres://postgres:postgres@localhost:%d/postgres?sslmode=disable", port)}, nil
}

// URL is the address of one database on the server.
func (s *Server) URL(db string) string {
	u, err := url.Parse(s.url)
	if err != nil {
		panic(err)
	}
	u.Path = "/" + db
	return u.String()
}

func (s *Server) Stop() error {
	if s.pg == nil {
		return nil
	}
	return s.pg.Stop()
}

// CreateDatabase creates name, optionally as a copy of template.
func (s *Server) CreateDatabase(ctx context.Context, name, template string) error {
	sql := "CREATE DATABASE " + pgx.Identifier{name}.Sanitize()
	if template != "" {
		sql += " TEMPLATE " + pgx.Identifier{template}.Sanitize()
	}
	return s.exec(ctx, sql)
}

func (s *Server) DropDatabase(ctx context.Context, name string) error {
	return s.exec(ctx, "DROP DATABASE IF EXISTS "+pgx.Identifier{name}.Sanitize()+" WITH (FORCE)")
}

func (s *Server) exec(ctx context.Context, sql string) error {
	conn, err := pgx.Connect(ctx, s.url)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	_, err = conn.Exec(ctx, sql)
	return err
}

var (
	shared  *Server
	counter atomic.Int64
	// Names carry the process id because packages tested in parallel may
	// share one server (TEST_DATABASE_URL).
	templateDB = fmt.Sprintf("hoops_template_%d", os.Getpid())
)

// Main runs a test binary against a shared server. bootstrap prepares the
// template database once; call it from TestMain:
//
//	func TestMain(m *testing.M) { os.Exit(pgtest.Main(m, bootstrap)) }
//
// PostgreSQL refuses to run as root, so inside a container set
// TEST_DATABASE_URL to use a running server instead of the embedded one.
func Main(m *testing.M, bootstrap func(ctx context.Context, url string) error) int {
	srv, cleanup, err := testServer()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer cleanup()

	ctx := context.Background()
	if err := srv.CreateDatabase(ctx, templateDB, ""); err != nil {
		fmt.Fprintln(os.Stderr, "pgtest: create template:", err)
		return 1
	}
	defer srv.DropDatabase(ctx, templateDB)
	if err := bootstrap(ctx, srv.URL(templateDB)); err != nil {
		fmt.Fprintln(os.Stderr, "pgtest: bootstrap:", err)
		return 1
	}
	shared = srv
	return m.Run()
}

func testServer() (*Server, func(), error) {
	if u := os.Getenv("TEST_DATABASE_URL"); u != "" {
		return &Server{url: u}, func() {}, nil
	}
	dir, err := os.MkdirTemp("", "hoops-pgtest-")
	if err != nil {
		return nil, nil, fmt.Errorf("pgtest: %w", err)
	}
	srv, err := Start(dir, 0, io.Discard)
	if err != nil {
		os.RemoveAll(dir)
		return nil, nil, err
	}
	return srv, func() { srv.Stop(); os.RemoveAll(dir) }, nil
}

// NewDB returns the URL of a fresh database cloned from the template. It is
// dropped when the test ends.
func NewDB(t testing.TB) string {
	t.Helper()
	if shared == nil {
		t.Fatal("pgtest: call pgtest.Main from TestMain")
	}
	name := fmt.Sprintf("hoops_test_%d_%d", os.Getpid(), counter.Add(1))
	if err := shared.CreateDatabase(context.Background(), name, templateDB); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { shared.DropDatabase(context.Background(), name) })
	return shared.URL(name)
}

func freePort() (uint32, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return uint32(l.Addr().(*net.TCPAddr).Port), nil
}
