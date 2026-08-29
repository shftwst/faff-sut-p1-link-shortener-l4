package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// failingReader returns an error on Read that is NOT an *http.MaxBytesError, so
// the shorten handler's read-error branch (invalid_request) is exercised.
type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("boom: simulated read fault") }

// decodeError decodes an error response body and asserts the shape invariants:
// a non-empty control-byte-free error slug and a non-empty control-byte-free
// message. It returns the decoded slug.
func decodeErrorBody(t *testing.T, body []byte) string {
	t.Helper()
	var er errorResponse
	if err := json.Unmarshal(body, &er); err != nil {
		t.Fatalf("error body is not JSON: %v (body=%q)", err, body)
	}
	if er.Error == "" {
		t.Fatalf("error slug is empty (body=%q)", body)
	}
	if hasControlByte(er.Error) {
		t.Fatalf("error slug contains a control byte: %q", er.Error)
	}
	if er.Message == "" {
		t.Fatalf("message is empty (body=%q)", body)
	}
	if hasControlByte(er.Message) {
		t.Fatalf("message contains a control byte: %q", er.Message)
	}
	return er.Error
}

// A shorten request whose body read fails with a non-MaxBytesError error MUST
// produce 400 + application/json + {"error":"invalid_request", ...}. This is the
// internal error row that no black-box HTTP client can reach, so it is covered
// here rather than by the code-blind holdout.
func TestShortenBodyReadErrorIsInvalidRequest(t *testing.T) {
	a := New(nil, nil) // the store is never reached on the read-error path
	req := httptest.NewRequest(http.MethodPost, "/shorten", failingReader{})
	rec := httptest.NewRecorder()

	a.shorten(rec, req)

	res := rec.Result()
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", res.StatusCode)
	}
	if ct := res.Header.Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", ct)
	}
	body, _ := io.ReadAll(res.Body)
	if slug := decodeErrorBody(t, body); slug != "invalid_request" {
		t.Fatalf("error slug = %q, want invalid_request", slug)
	}
}

// writeJSONError, called directly for every (status, slug, message) in the error
// table, MUST always set Content-Type application/json and produce a body that
// decodes to an object with a non-empty control-byte-free error and message. This
// pins the shape for every row (including the internal 500/invalid_request rows)
// so none can drift.
func TestWriteJSONErrorShapeAllSlugs(t *testing.T) {
	cases := []struct {
		status  int
		slug    string
		message string
	}{
		{http.StatusRequestEntityTooLarge, "body_too_large", "request body too large"},
		{http.StatusBadRequest, "invalid_request", "could not read request body"},
		{http.StatusBadRequest, "invalid_json", "invalid JSON body"},
		{http.StatusBadRequest, "invalid_url", "invalid url"},
		{http.StatusBadRequest, "ttl_too_large", "ttl_seconds too large"},
		{http.StatusNotFound, "not_found", "not found"},
		{http.StatusInternalServerError, "internal", "internal error"},
	}
	for _, c := range cases {
		rec := httptest.NewRecorder()
		writeJSONError(rec, c.status, c.slug, c.message)
		res := rec.Result()
		if res.StatusCode != c.status {
			t.Fatalf("slug %q: status = %d, want %d", c.slug, res.StatusCode, c.status)
		}
		if ct := res.Header.Get("Content-Type"); ct != "application/json" {
			t.Fatalf("slug %q: Content-Type = %q, want application/json", c.slug, ct)
		}
		body, _ := io.ReadAll(res.Body)
		if slug := decodeErrorBody(t, body); slug != c.slug {
			t.Fatalf("decoded slug = %q, want %q", slug, c.slug)
		}
		// The 500 body must not leak internals: it carries only the fixed literals.
		if c.status == http.StatusInternalServerError && strings.Contains(string(body), "boom") {
			t.Fatalf("500 body leaked internal detail: %q", body)
		}
	}
}
