// Package migrate applies the embedded SQL migrations at startup, tracked by a
// schema_migrations bookkeeping table and serialised by a Postgres
// transaction-level advisory lock so concurrent starters cannot race.
package migrate

import (
	"context"
	"fmt"
	"io/fs"
	"sort"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shftwst/link-shortener/migrations"
)

// AdvisoryLockKey is a fixed key for pg_advisory_xact_lock. Any starter takes
// this exact lock, so migrations are globally serialised across replicas and
// restarts. Exported so tests can hold the same key to prove serialisation.
const AdvisoryLockKey int64 = 6820260829

// Run applies every embedded migration not yet recorded in schema_migrations,
// in id (filename) order, inside a single advisory-locked transaction. A
// concurrent second starter blocks on the lock, then finds every migration
// already recorded and applies nothing.
func Run(ctx context.Context, pool *pgxpool.Pool) error {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("migrate: acquire connection: %w", err)
	}
	defer conn.Release()

	tx, err := conn.Begin(ctx)
	if err != nil {
		return fmt.Errorf("migrate: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Serialise all starters. The lock is released automatically at COMMIT/ROLLBACK.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, AdvisoryLockKey); err != nil {
		return fmt.Errorf("migrate: advisory lock: %w", err)
	}

	// Bookkeeping table. Safe under the lock even on first run.
	if _, err := tx.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			id         text        PRIMARY KEY,
			applied_at timestamptz NOT NULL DEFAULT now()
		)`); err != nil {
		return fmt.Errorf("migrate: ensure schema_migrations: %w", err)
	}

	applied, err := loadApplied(ctx, tx)
	if err != nil {
		return err
	}

	ids, err := migrationIDs()
	if err != nil {
		return err
	}

	for _, id := range ids {
		if _, done := applied[id]; done {
			continue
		}
		sqlBytes, err := migrations.FS.ReadFile(id)
		if err != nil {
			return fmt.Errorf("migrate: read %s: %w", id, err)
		}
		// The whole file is applied as one Exec inside the locked transaction,
		// so every migration must be transaction-safe: a statement that cannot
		// run inside a transaction block (CREATE INDEX CONCURRENTLY, VACUUM,
		// CREATE DATABASE) does not belong in a migration file here. 0001 is a
		// single CREATE TABLE. Adding such a statement later needs a runner
		// change, not just a new file.
		if _, err := tx.Exec(ctx, string(sqlBytes)); err != nil {
			return fmt.Errorf("migrate: apply %s: %w", id, err)
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO schema_migrations (id) VALUES ($1)`, id); err != nil {
			return fmt.Errorf("migrate: record %s: %w", id, err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("migrate: commit: %w", err)
	}
	return nil
}

func loadApplied(ctx context.Context, tx pgx.Tx) (map[string]struct{}, error) {
	rows, err := tx.Query(ctx, `SELECT id FROM schema_migrations`)
	if err != nil {
		return nil, fmt.Errorf("migrate: read applied ids: %w", err)
	}
	defer rows.Close()

	applied := make(map[string]struct{})
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("migrate: scan applied id: %w", err)
		}
		applied[id] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("migrate: iterate applied ids: %w", err)
	}
	return applied, nil
}

// migrationIDs returns the embedded migration filenames in ascending id order.
func migrationIDs() ([]string, error) {
	entries, err := fs.ReadDir(migrations.FS, ".")
	if err != nil {
		return nil, fmt.Errorf("migrate: list embedded migrations: %w", err)
	}
	ids := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		ids = append(ids, e.Name())
	}
	sort.Strings(ids)
	return ids, nil
}
