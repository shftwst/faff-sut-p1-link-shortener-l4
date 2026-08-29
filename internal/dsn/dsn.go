// Package dsn redacts Postgres connection strings for safe logging.
package dsn

import (
	"fmt"
	"net/url"
	"strings"
)

// Redact returns a log-safe rendering of a Postgres DATABASE_URL: it keeps the
// host and database name and strips the password. It handles both DSN forms:
//
//   - URL form:            postgres://user:pass@host:5432/db?sslmode=disable
//     (including a percent-encoded password such as p%40ss / p%3Ass)
//   - keyword/value form:  host=... user=... password=... dbname=...
//
// The returned string never contains the password bytes (in either their raw
// or percent-encoded rendering).
func Redact(databaseURL string) string {
	s := strings.TrimSpace(databaseURL)
	if s == "" {
		return "(empty)"
	}

	if strings.HasPrefix(s, "postgres://") || strings.HasPrefix(s, "postgresql://") {
		u, err := url.Parse(s)
		if err != nil {
			// Never fall back to echoing the raw DSN; a parse failure is reported
			// without any of the original bytes.
			return "postgres://[unparseable-dsn-redacted]"
		}
		user := ""
		if u.User != nil {
			user = u.User.Username()
		}
		host := u.Host // host[:port] only; url.Parse keeps userinfo separate
		db := strings.TrimPrefix(u.Path, "/")
		if user != "" {
			return fmt.Sprintf("postgres://%s@%s/%s", user, host, db)
		}
		return fmt.Sprintf("postgres://%s/%s", host, db)
	}

	// keyword/value form: drop any password token, keep the rest.
	fields := strings.Fields(s)
	kept := make([]string, 0, len(fields))
	for _, f := range fields {
		if strings.HasPrefix(strings.ToLower(f), "password=") {
			continue
		}
		kept = append(kept, f)
	}
	return strings.Join(kept, " ")
}
