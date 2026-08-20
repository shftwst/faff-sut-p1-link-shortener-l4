// Package dsn extracts non-secret metadata from a PostgreSQL connection
// string using the driver's own parser. It exists so connection-failure
// logs can name the host, port, and database without ever emitting the
// password or the raw DSN.
package dsn

import (
	"fmt"

	"github.com/jackc/pgx/v5"
)

// SafeMetadata parses the DSN with pgx's own parser and returns a log-safe
// "host=<h> port=<p> db=<d>" string. The password and the raw DSN are never
// included. If the DSN cannot be parsed it returns a fixed placeholder rather
// than echoing any of the input bytes (which could carry the credential).
func SafeMetadata(rawDSN string) string {
	cfg, err := pgx.ParseConfig(rawDSN)
	if err != nil {
		return "host=<unparseable> port=<unparseable> db=<unparseable>"
	}
	return fmt.Sprintf("host=%s port=%d db=%s", cfg.Host, cfg.Port, cfg.Database)
}
