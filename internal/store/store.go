// Package store is the datastore layer over pgx for links.
package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shftwst/link-shortener/internal/code"
)

// maxCreateAttempts bounds the code-collision retry loop.
const maxCreateAttempts = 5

// ErrCodeExhausted is returned when a unique code could not be minted within
// maxCreateAttempts (astronomically unlikely for a near-empty keyspace).
var ErrCodeExhausted = errors.New("store: could not mint a unique code after retries")

// Store persists and resolves links.
type Store struct {
	pool *pgxpool.Pool
}

// New wraps a pgx pool.
func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

// Create stores the exact validated submitted url string (no normalisation) under
// a freshly minted 7-char base62 code. When ttlSeconds is nil the code never
// expires (expires_at NULL); when non-nil the absolute expiry is computed in SQL
// against the database clock (expires_at = now() + make_interval(secs => $3)),
// so mint and resolve share one clock. On a 23505 unique-violation it retries
// with a new code.
func (s *Store) Create(ctx context.Context, url string, ttlSeconds *int) (string, error) {
	for attempt := 0; attempt < maxCreateAttempts; attempt++ {
		c, err := code.New()
		if err != nil {
			return "", err
		}
		if ttlSeconds == nil {
			_, err = s.pool.Exec(ctx,
				`INSERT INTO links (code, url, expires_at) VALUES ($1, $2, NULL)`, c, url)
		} else {
			_, err = s.pool.Exec(ctx,
				`INSERT INTO links (code, url, expires_at) VALUES ($1, $2, now() + make_interval(secs => $3))`,
				c, url, *ttlSeconds)
		}
		if err == nil {
			return c, nil
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			continue // primary-key collision, retry with a fresh code
		}
		return "", err
	}
	return "", ErrCodeExhausted
}

// Resolve returns the stored url for a non-expired code. found is false when no
// row exists or the row has expired. Expiry is evaluated on the database clock
// (expires_at IS NULL OR expires_at > now()), the same clock the TTL was written
// against, so there is no mixed-clock seam.
func (s *Store) Resolve(ctx context.Context, code string) (url string, found bool, err error) {
	err = s.pool.QueryRow(ctx,
		`SELECT url FROM links WHERE code = $1 AND (expires_at IS NULL OR expires_at > now())`, code).Scan(&url)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return url, true, nil
}
