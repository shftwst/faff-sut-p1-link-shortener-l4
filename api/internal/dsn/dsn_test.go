package dsn

import (
	"strings"
	"testing"
)

func TestSafeMetadataOmitsPassword(t *testing.T) {
	const password = "s3cr3t-pw"
	raw := "postgres://app:" + password + "@datastore:5432/linkshortener"

	got := SafeMetadata(raw)

	if strings.Contains(got, password) {
		t.Fatalf("SafeMetadata leaked the password: %q", got)
	}
	if strings.Contains(got, "app:") {
		t.Fatalf("SafeMetadata leaked credentials: %q", got)
	}
	for _, want := range []string{"host=datastore", "port=5432", "db=linkshortener"} {
		if !strings.Contains(got, want) {
			t.Fatalf("SafeMetadata missing %q, got %q", want, got)
		}
	}
}

func TestSafeMetadataNeverEchoesUnparseableInput(t *testing.T) {
	// A malformed DSN could still carry a secret; the function must not echo it.
	const password = "leak-me"
	raw := "::::not a dsn " + password
	got := SafeMetadata(raw)
	if strings.Contains(got, password) {
		t.Fatalf("SafeMetadata echoed unparseable input containing a secret: %q", got)
	}
}
