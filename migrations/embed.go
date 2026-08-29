// Package migrations holds the SQL migration files, embedded into the binary
// via go:embed so the SQL ships inside the final image with no COPY or volume
// mount at runtime. The schema_migrations-tracked runner in internal/migrate
// consumes this embed.FS.
package migrations

import "embed"

// FS is the embedded set of migration files (migrations/NNNN_*.sql), applied
// in filename (id) order by the internal/migrate runner.
//
//go:embed *.sql
var FS embed.FS
