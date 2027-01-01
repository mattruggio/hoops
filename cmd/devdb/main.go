// Command devdb runs a local PostgreSQL 17 for development without Docker,
// keeping its data between runs.
//
//	go run ./cmd/devdb
//	DATABASE_URL=<printed url> go run ./cmd/hoops
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/mattruggio/hoops/internal/pgtest"
)

func main() {
	dir := flag.String("dir", "tmp/devdb", "data directory")
	port := flag.Uint("port", 54330, "port to listen on")
	flag.Parse()
	if err := run(*dir, uint32(*port)); err != nil {
		log.Fatal(err)
	}
}

func run(dir string, port uint32) error {
	_, err := os.Stat(filepath.Join(dir, "data", "PG_VERSION"))
	fresh := errors.Is(err, os.ErrNotExist)

	srv, err := pgtest.Start(dir, port, io.Discard)
	if err != nil {
		return err
	}
	defer srv.Stop()
	if fresh {
		if err := srv.CreateDatabase(context.Background(), "hoops", ""); err != nil {
			return err
		}
	}
	fmt.Printf("DATABASE_URL='%s'\n", srv.URL("hoops"))

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	<-sig
	return nil
}
