package dsn

import "strings"

import "testing"

func TestRedactURLForm(t *testing.T) {
	const pass = "s3cr3tP4ss"
	in := "postgres://appuser:" + pass + "@db.internal:5432/linksdb?sslmode=disable"
	got := Redact(in)
	if strings.Contains(got, pass) {
		t.Fatalf("redacted DSN %q still contains the password", got)
	}
	if !strings.Contains(got, "db.internal") {
		t.Fatalf("redacted DSN %q lost the host", got)
	}
	if !strings.Contains(got, "linksdb") {
		t.Fatalf("redacted DSN %q lost the database name", got)
	}
}

func TestRedactURLFormPercentEncoded(t *testing.T) {
	// Password p@ss:word encoded as p%40ss%3Aword.
	const rawEncoded = "p%40ss%3Aword"
	const decoded = "p@ss:word"
	in := "postgres://appuser:" + rawEncoded + "@db.internal:5432/linksdb"
	got := Redact(in)
	if strings.Contains(got, rawEncoded) {
		t.Fatalf("redacted DSN %q still contains the encoded password bytes", got)
	}
	if strings.Contains(got, decoded) {
		t.Fatalf("redacted DSN %q still contains the decoded password bytes", got)
	}
	if !strings.Contains(got, "db.internal") || !strings.Contains(got, "linksdb") {
		t.Fatalf("redacted DSN %q lost host or database", got)
	}
}

func TestRedactKeywordValueForm(t *testing.T) {
	const pass = "hunter2SECRET"
	in := "host=db.internal port=5432 user=appuser password=" + pass + " dbname=linksdb sslmode=disable"
	got := Redact(in)
	if strings.Contains(got, pass) {
		t.Fatalf("redacted DSN %q still contains the password", got)
	}
	if !strings.Contains(got, "db.internal") {
		t.Fatalf("redacted DSN %q lost the host", got)
	}
	if !strings.Contains(got, "linksdb") {
		t.Fatalf("redacted DSN %q lost the database name", got)
	}
}
