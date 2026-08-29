// Command api is the link-shortener HTTP service. With -healthcheck it instead
// probes its own /healthz and exits 0/1 (the compose healthcheck for the
// distroless image, which has no curl/shell).
package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shftwst/link-shortener/internal/dsn"
	"github.com/shftwst/link-shortener/internal/httpapi"
	"github.com/shftwst/link-shortener/internal/migrate"
	"github.com/shftwst/link-shortener/internal/store"
)

func main() {
	healthcheck := flag.Bool("healthcheck", false,
		"probe http://localhost:$PORT/healthz, exit 0 on 200 else 1, do not start the server")
	flag.Parse()

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	// Healthcheck mode needs no database config; resolve it before the
	// DATABASE_URL fail-fast so the compose probe never depends on the DB env.
	if *healthcheck {
		os.Exit(runHealthcheck(port))
	}

	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		log.Fatal("DATABASE_URL is required") // exits with status 1
	}

	ctx := context.Background()

	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		// Never log the raw DATABASE_URL — only a redacted DSN (host + database).
		log.Fatalf("connect to database failed (dsn=%s): %v", dsn.Redact(databaseURL), err)
	}
	defer pool.Close()

	if err := migrate.Run(ctx, pool); err != nil {
		log.Fatalf("startup migration failed (dsn=%s): %v", dsn.Redact(databaseURL), err)
	}

	st := store.New(pool)
	api := httpapi.New(st, pool)

	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           api.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	log.Printf("link-shortener listening on :%s (db=%s)", port, dsn.Redact(databaseURL))
	if err := srv.ListenAndServe(); err != nil {
		log.Fatalf("server stopped: %v", err)
	}
}

// runHealthcheck GETs the local /healthz and returns a process exit code.
func runHealthcheck(port string) int {
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get("http://localhost:" + port + "/healthz")
	if err != nil {
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		return 0
	}
	return 1
}
