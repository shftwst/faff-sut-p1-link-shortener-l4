//go:build integration

// Package integration exercises the acceptance scenarios against a running
// stack. It is driven by the run-tests harness, which sets API_BASE_URL (the
// api base, e.g. http://api:8080) and DATABASE_URL (the compose db).
//
// The lifecycle scenarios that need container operations — api-restart
// persistence, PORT-honoured, and the missing-DATABASE_URL non-zero exit — are
// driven by scripts/run-tests.sh rather than from inside this network-resident
// test binary.
package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shftwst/link-shortener/internal/migrate"
)

var codeShape = regexp.MustCompile(`^[0-9A-Za-z]{7}$`)

func apiBase(t *testing.T) string {
	base := os.Getenv("API_BASE_URL")
	if base == "" {
		t.Fatal("API_BASE_URL is required for integration tests")
	}
	return strings.TrimRight(base, "/")
}

func databaseURL(t *testing.T) string {
	u := os.Getenv("DATABASE_URL")
	if u == "" {
		t.Fatal("DATABASE_URL is required for integration tests")
	}
	return u
}

// noRedirectClient never follows redirects, so resolve responses are observed
// as the raw 302 + Location.
func noRedirectClient() *http.Client {
	return &http.Client{
		Timeout: 10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func mint(t *testing.T, base, submittedURL string) string {
	t.Helper()
	body := fmt.Sprintf(`{"url":%q}`, submittedURL)
	resp, err := http.Post(base+"/shorten", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("POST /shorten: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("POST /shorten status=%d body=%s", resp.StatusCode, b)
	}
	var out struct {
		Code string `json:"code"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("decode mint response: %v", err)
	}
	if !codeShape.MatchString(out.Code) {
		t.Fatalf("minted code %q does not match ^[0-9A-Za-z]{7}$", out.Code)
	}
	return out.Code
}

// mintWithTTL mints a code with an explicit ttl_seconds and asserts 201 + a
// shaped code. ttlSeconds is embedded as a raw JSON integer.
func mintWithTTL(t *testing.T, base, submittedURL string, ttlSeconds int) string {
	t.Helper()
	body := fmt.Sprintf(`{"url":%q,"ttl_seconds":%d}`, submittedURL, ttlSeconds)
	resp, err := http.Post(base+"/shorten", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("POST /shorten (ttl=%d): %v", ttlSeconds, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("POST /shorten (ttl=%d) status=%d body=%s", ttlSeconds, resp.StatusCode, b)
	}
	var out struct {
		Code string `json:"code"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("decode mint response: %v", err)
	}
	if !codeShape.MatchString(out.Code) {
		t.Fatalf("minted code %q does not match ^[0-9A-Za-z]{7}$", out.Code)
	}
	return out.Code
}

// resolveStatus returns the resolve status and Location for a code, never
// following redirects.
func resolveStatus(t *testing.T, base, c string) (int, string) {
	t.Helper()
	resp, err := noRedirectClient().Get(base + "/" + c)
	if err != nil {
		t.Fatalf("GET /%s: %v", c, err)
	}
	defer resp.Body.Close()
	return resp.StatusCode, resp.Header.Get("Location")
}

// Scenario: mint returns 201 with a shaped code.
func TestMintReturns201AndShapedCode(t *testing.T) {
	base := apiBase(t)
	_ = mint(t, base, "https://example.com/hello")
}

// Scenario: a code minted with ttl_seconds 1 stops resolving (404) once expired.
// The wait is strictly greater than the TTL and the expiry is evaluated on the
// single database clock, so the 404-after-expiry outcome is deterministic, not a
// timing race (over-waiting only strengthens it).
func TestTTLExpiresCodeReturns404(t *testing.T) {
	base := apiBase(t)
	const u = "https://example.com/ttl-expires"
	c := mintWithTTL(t, base, u, 1)

	// Immediately after minting it must still resolve (302).
	if code, loc := resolveStatus(t, base, c); code != http.StatusFound || loc != u {
		t.Fatalf("pre-expiry resolve = %d %q, want 302 %q", code, loc, u)
	}

	time.Sleep(4 * time.Second) // strictly > the 1s TTL (spec: at least 3s)

	if code, _ := resolveStatus(t, base, c); code != http.StatusNotFound {
		t.Fatalf("post-expiry resolve = %d, want 404", code)
	}
}

// Scenario: a negative ttl_seconds means no expiry — the code resolves 302.
func TestNegativeTTLNoExpiry(t *testing.T) {
	base := apiBase(t)
	const u = "https://example.com/ttl-negative"
	c := mintWithTTL(t, base, u, -1)
	if code, loc := resolveStatus(t, base, c); code != http.StatusFound || loc != u {
		t.Fatalf("negative-ttl resolve = %d %q, want 302 %q", code, loc, u)
	}
}

// Scenario: a zero ttl_seconds means no expiry — the code resolves 302.
func TestZeroTTLNoExpiry(t *testing.T) {
	base := apiBase(t)
	const u = "https://example.com/ttl-zero"
	c := mintWithTTL(t, base, u, 0)
	if code, loc := resolveStatus(t, base, c); code != http.StatusFound || loc != u {
		t.Fatalf("zero-ttl resolve = %d %q, want 302 %q", code, loc, u)
	}
}

// Scenario: a large-but-valid ttl_seconds (3600) resolves 302 immediately.
func TestLargeTTLResolvesImmediately(t *testing.T) {
	base := apiBase(t)
	const u = "https://example.com/ttl-3600"
	c := mintWithTTL(t, base, u, 3600)
	if code, loc := resolveStatus(t, base, c); code != http.StatusFound || loc != u {
		t.Fatalf("3600-ttl resolve = %d %q, want 302 %q", code, loc, u)
	}
}

// Scenario: an omitted ttl_seconds means no expiry — the code resolves 302.
func TestNoTTLFieldNoExpiry(t *testing.T) {
	base := apiBase(t)
	const u = "https://example.com/ttl-absent"
	c := mint(t, base, u) // mint sends no ttl_seconds field
	if code, loc := resolveStatus(t, base, c); code != http.StatusFound || loc != u {
		t.Fatalf("no-ttl resolve = %d %q, want 302 %q", code, loc, u)
	}
}

// Scenario: a ttl_seconds above the ten-year cap is rejected with 400.
func TestTTLAboveCapRejected(t *testing.T) {
	base := apiBase(t)
	client := &http.Client{Timeout: 10 * time.Second}
	body := `{"url":"https://example.com/ttl-huge","ttl_seconds":999999999999}`
	resp, err := client.Post(base+"/shorten", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("over-cap ttl POST: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("over-cap ttl status = %d, want 400", resp.StatusCode)
	}
}

// Scenario: resolve returns 302 with a byte-for-byte Location.
//
// The inputs are deliberately NOT normaliser fixed points: each carries a form
// a URL normaliser (uppercase scheme/host, explicit :443, redundant // and /./
// segments, unsorted query, percent-encoded reserved bytes) would rewrite. A
// server that re-serialised or normalised the stored URL would fail these; only
// verbatim storage + a verbatim Location write passes.
func TestResolveByteEqualLocation(t *testing.T) {
	base := apiBase(t)
	cases := []string{
		"https://Example.COM/Path/To?x=1&y=2#Frag",
		"HTTPS://Example.COM:443/a//b/./c?z=1&a=2#Frag",
		"http://host.example/p%2Fq?b=2&a=1",
	}
	for _, submitted := range cases {
		c := mint(t, base, submitted)
		resp, err := noRedirectClient().Get(base + "/" + c)
		if err != nil {
			t.Fatalf("GET /%s: %v", c, err)
		}
		if resp.StatusCode != http.StatusFound {
			resp.Body.Close()
			t.Fatalf("resolve status = %d, want 302 (url %q)", resp.StatusCode, submitted)
		}
		loc := resp.Header.Get("Location")
		resp.Body.Close()
		if loc != submitted {
			t.Fatalf("Location = %q, want byte-equal %q", loc, submitted)
		}
	}
}

// Scenario: a well-shaped but never-issued code returns 404.
func TestUnknownCodeIs404(t *testing.T) {
	base := apiBase(t)
	resp, err := noRedirectClient().Get(base + "/ZZZ0000") // shaped, never minted
	if err != nil {
		t.Fatalf("GET unknown: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown code status = %d, want 404", resp.StatusCode)
	}
}

// Scenario: a single-segment path failing the shape returns 404.
func TestMalformedPathIs404(t *testing.T) {
	base := apiBase(t)
	for _, seg := range []string{"abc", "abcdefghijklmnopqrst", "abc!123", "123456"} {
		resp, err := noRedirectClient().Get(base + "/" + seg)
		if err != nil {
			t.Fatalf("GET /%s: %v", seg, err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("malformed %q status = %d, want 404", seg, resp.StatusCode)
		}
	}
}

// Scenario: the same URL minted twice yields different codes.
func TestSameURLDifferentCodes(t *testing.T) {
	base := apiBase(t)
	const u = "https://example.com/same"
	c1 := mint(t, base, u)
	c2 := mint(t, base, u)
	if c1 == c2 {
		t.Fatalf("expected different codes for the same URL, both = %q", c1)
	}
}

// Scenario: /healthz returns 200.
func TestHealthzOK(t *testing.T) {
	base := apiBase(t)
	resp, err := http.Get(base + "/healthz")
	if err != nil {
		t.Fatalf("GET /healthz: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("/healthz status = %d, want 200", resp.StatusCode)
	}
}

// Scenario: the links table exists (created by the startup migration).
func TestLinksTableExists(t *testing.T) {
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, databaseURL(t))
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer conn.Close(ctx)
	var regclass *string
	if err := conn.QueryRow(ctx, `SELECT to_regclass('public.links')::text`).Scan(&regclass); err != nil {
		t.Fatalf("query to_regclass: %v", err)
	}
	if regclass == nil || *regclass != "links" {
		t.Fatalf("links table not found (to_regclass = %v)", regclass)
	}
}

// Scenario: input-validation rejections return 400; a valid url still returns 201.
func TestInputValidation(t *testing.T) {
	base := apiBase(t)
	client := &http.Client{Timeout: 10 * time.Second}

	reject := func(name, rawJSON string) {
		resp, err := client.Post(base+"/shorten", "application/json", strings.NewReader(rawJSON))
		if err != nil {
			t.Fatalf("%s POST: %v", name, err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("%s status = %d, want 400", name, resp.StatusCode)
		}
	}

	reject("empty-url", `{"url":""}`)
	reject("relative-url", `{"url":"/foo/bar"}`)
	reject("non-http-scheme", `{"url":"ftp://example.com/x"}`)
	reject("no-host", `{"url":"http:///nohost"}`)
	reject("control-byte", "{\"url\":\"https://example.com/\"}")
	reject("ttl-wrong-type", `{"url":"https://example.com/ok","ttl_seconds":"not-an-int"}`)
	reject("not-json", `this is not json`)

	// A valid url (with an integer ttl_seconds, ignored this epic) still mints.
	resp, err := client.Post(base+"/shorten", "application/json",
		strings.NewReader(`{"url":"https://example.com/valid","ttl_seconds":3600}`))
	if err != nil {
		t.Fatalf("valid POST: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("valid url status = %d, want 201", resp.StatusCode)
	}
}

// Scenario: an over-cap body returns 400 or 413 and the process survives.
func TestOversizeBodyRejected(t *testing.T) {
	base := apiBase(t)
	client := &http.Client{Timeout: 10 * time.Second}

	big := strings.Repeat("A", 64*1024) // 64 KiB, well over the 8 KiB cap
	body := fmt.Sprintf(`{"url":"https://example.com/%s"}`, big)
	resp, err := client.Post(base+"/shorten", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("oversize POST: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest && resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversize status = %d, want 400 or 413", resp.StatusCode)
	}

	// The server is still alive afterwards.
	h, err := client.Get(base + "/healthz")
	if err != nil {
		t.Fatalf("post-oversize healthz: %v", err)
	}
	defer h.Body.Close()
	if h.StatusCode != http.StatusOK {
		t.Fatalf("post-oversize healthz = %d, want 200 (process survived)", h.StatusCode)
	}
}

// Scenario: two concurrent migration runs against a fresh database both succeed
// and the links table exists exactly once (the advisory lock serialises them).
func TestConcurrentStartupMigration(t *testing.T) {
	ctx := context.Background()
	freshDSN, cleanup := newFreshDB(t)
	defer cleanup()

	pool, err := pgxpool.New(ctx, freshDSN)
	if err != nil {
		t.Fatalf("pool for fresh db: %v", err)
	}
	defer pool.Close()

	const starters = 8
	var wg sync.WaitGroup
	errs := make([]error, starters)
	for i := 0; i < starters; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			errs[idx] = migrate.Run(ctx, pool)
		}(i)
	}
	wg.Wait()

	for i, e := range errs {
		if e != nil {
			t.Fatalf("concurrent migrate starter %d failed: %v", i, e)
		}
	}

	var regclass *string
	if err := pool.QueryRow(ctx, `SELECT to_regclass('public.links')::text`).Scan(&regclass); err != nil {
		t.Fatalf("to_regclass after concurrent migrate: %v", err)
	}
	if regclass == nil || *regclass != "links" {
		t.Fatalf("links table missing after concurrent migrate (to_regclass = %v)", regclass)
	}

	var count int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM schema_migrations WHERE id = '0001_create_links.sql'`).Scan(&count); err != nil {
		t.Fatalf("count schema_migrations: %v", err)
	}
	if count != 1 {
		t.Fatalf("migration 0001 recorded %d times, want exactly 1", count)
	}
}

// TestAdvisoryLockSerialisesMigration deterministically proves the advisory
// lock serialises starters: while a dedicated session holds the migration lock,
// migrate.Run must block; once the lock is released it must complete cleanly.
// (Unlike the count-based concurrent test above, this forces the race window
// rather than relying on scheduling luck to hit it.)
func TestAdvisoryLockSerialisesMigration(t *testing.T) {
	ctx := context.Background()
	freshDSN, cleanup := newFreshDB(t)
	defer cleanup()

	// Hold the migration advisory lock on a dedicated session.
	holder, err := pgx.Connect(ctx, freshDSN)
	if err != nil {
		t.Fatalf("holder connect: %v", err)
	}
	defer holder.Close(ctx)
	htx, err := holder.Begin(ctx)
	if err != nil {
		t.Fatalf("holder begin: %v", err)
	}
	if _, err := htx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, migrate.AdvisoryLockKey); err != nil {
		t.Fatalf("holder acquire lock: %v", err)
	}

	pool, err := pgxpool.New(ctx, freshDSN)
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	defer pool.Close()

	done := make(chan error, 1)
	go func() { done <- migrate.Run(ctx, pool) }()

	// While the lock is held, migrate.Run must NOT complete.
	select {
	case err := <-done:
		t.Fatalf("migrate.Run completed while the lock was held (err=%v) — not serialised", err)
	case <-time.After(1500 * time.Millisecond):
		// expected: still blocked on the advisory lock
	}

	// Release the lock; migrate.Run must now complete cleanly.
	if err := htx.Commit(ctx); err != nil {
		t.Fatalf("holder release lock: %v", err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("migrate.Run after lock release: %v", err)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("migrate.Run did not complete within 15s after the lock was released")
	}

	var regclass *string
	if err := pool.QueryRow(ctx, `SELECT to_regclass('public.links')::text`).Scan(&regclass); err != nil {
		t.Fatalf("to_regclass after serialised migrate: %v", err)
	}
	if regclass == nil || *regclass != "links" {
		t.Fatalf("links missing after serialised migrate (to_regclass = %v)", regclass)
	}
}

// newFreshDB creates a throwaway database and returns its DSN plus a cleanup.
func newFreshDB(t *testing.T) (string, func()) {
	t.Helper()
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, databaseURL(t))
	if err != nil {
		t.Fatalf("admin connect: %v", err)
	}
	dbName := fmt.Sprintf("migtest_%d_%d", time.Now().UnixNano(), rand.Intn(100000))
	if _, err := admin.Exec(ctx, `CREATE DATABASE `+pgx.Identifier{dbName}.Sanitize()); err != nil {
		admin.Close(ctx)
		t.Fatalf("create test database: %v", err)
	}
	cleanup := func() {
		_, _ = admin.Exec(ctx,
			`SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = $1`, dbName)
		_, _ = admin.Exec(ctx, `DROP DATABASE IF EXISTS `+pgx.Identifier{dbName}.Sanitize())
		admin.Close(ctx)
	}
	return replaceDBName(databaseURL(t), dbName), cleanup
}

// replaceDBName swaps the database segment of a Postgres URL-form DSN.
func replaceDBName(dsn, dbName string) string {
	q := ""
	if i := strings.IndexByte(dsn, '?'); i >= 0 {
		q = dsn[i:]
		dsn = dsn[:i]
	}
	slash := strings.LastIndexByte(dsn, '/')
	return dsn[:slash+1] + dbName + q
}

// postRaw sends a raw string body to POST /shorten and returns the response.
func postRaw(t *testing.T, base, rawJSON string) *http.Response {
	t.Helper()
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Post(base+"/shorten", "application/json", strings.NewReader(rawJSON))
	if err != nil {
		t.Fatalf("POST /shorten: %v", err)
	}
	return resp
}

// assertErrorShape asserts a response is status `wantStatus`, Content-Type
// application/json, and a JSON body whose `error` field equals `wantSlug`.
func assertErrorShape(t *testing.T, resp *http.Response, wantStatus int, wantSlug string) {
	t.Helper()
	defer resp.Body.Close()
	if resp.StatusCode != wantStatus {
		t.Fatalf("status = %d, want %d", resp.StatusCode, wantStatus)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", ct)
	}
	var body struct {
		Error   string `json:"error"`
		Message string `json:"message"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("error body is not JSON: %v", err)
	}
	if body.Error != wantSlug {
		t.Fatalf("error slug = %q, want %q", body.Error, wantSlug)
	}
	if body.Message == "" {
		t.Fatalf("message is empty for slug %q", wantSlug)
	}
}

// Scenario: a non-JSON body returns 400 + application/json + error "invalid_json".
func TestErrorShapeInvalidJSON(t *testing.T) {
	base := apiBase(t)
	assertErrorShape(t, postRaw(t, base, `this is not json`), http.StatusBadRequest, "invalid_json")
}

// Scenario: a well-formed body with a wrong-type ttl_seconds returns 400 + JSON +
// error "invalid_json" (the second, distinct invalid_json trigger).
func TestErrorShapeWrongTypeTTLIsInvalidJSON(t *testing.T) {
	base := apiBase(t)
	assertErrorShape(t, postRaw(t, base, `{"url":"https://example.com/x","ttl_seconds":"100"}`),
		http.StatusBadRequest, "invalid_json")
}

// Scenario: a non-absolute-http(s) url returns 400 + JSON + error "invalid_url".
func TestErrorShapeInvalidURL(t *testing.T) {
	base := apiBase(t)
	assertErrorShape(t, postRaw(t, base, `{"url":"/foo/bar"}`), http.StatusBadRequest, "invalid_url")
}

// Scenario: a ttl_seconds above the ten-year cap returns 400 + JSON + error
// "ttl_too_large".
func TestErrorShapeTTLTooLarge(t *testing.T) {
	base := apiBase(t)
	assertErrorShape(t, postRaw(t, base, `{"url":"https://example.com/x","ttl_seconds":999999999999}`),
		http.StatusBadRequest, "ttl_too_large")
}

// Scenario: an over-cap body returns 413 + JSON + error "body_too_large".
func TestErrorShapeBodyTooLarge(t *testing.T) {
	base := apiBase(t)
	big := strings.Repeat("A", 64*1024) // 64 KiB, well over the 8 KiB cap
	body := fmt.Sprintf(`{"url":"https://example.com/%s"}`, big)
	assertErrorShape(t, postRaw(t, base, body), http.StatusRequestEntityTooLarge, "body_too_large")
}

// Scenario: a well-shaped but unknown code returns 404 + JSON + error "not_found".
func TestErrorShapeUnknownCodeNotFound(t *testing.T) {
	base := apiBase(t)
	resp, err := noRedirectClient().Get(base + "/ZZZ0000")
	if err != nil {
		t.Fatalf("GET unknown: %v", err)
	}
	assertErrorShape(t, resp, http.StatusNotFound, "not_found")
}

// Scenario: a shape-failing path segment returns 404 + JSON + error "not_found".
func TestErrorShapeMalformedPathNotFound(t *testing.T) {
	base := apiBase(t)
	resp, err := noRedirectClient().Get(base + "/abc!123")
	if err != nil {
		t.Fatalf("GET malformed: %v", err)
	}
	assertErrorShape(t, resp, http.StatusNotFound, "not_found")
}

// Scenario: an expired code returns 404 + JSON + error "not_found".
func TestErrorShapeExpiredCodeNotFound(t *testing.T) {
	base := apiBase(t)
	c := mintWithTTL(t, base, "https://example.com/err-expired", 1)
	time.Sleep(4 * time.Second) // strictly > the 1s TTL (spec: at least 3s)
	resp, err := noRedirectClient().Get(base + "/" + c)
	if err != nil {
		t.Fatalf("GET expired: %v", err)
	}
	assertErrorShape(t, resp, http.StatusNotFound, "not_found")
}

// Scenario: the 201 success path still returns application/json with a shaped code.
func TestSuccessMintStillJSON(t *testing.T) {
	base := apiBase(t)
	resp := postRaw(t, base, `{"url":"https://example.com/ok-json"}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("status = %d, want 201", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", ct)
	}
	var out struct {
		Code string `json:"code"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("decode 201 body: %v", err)
	}
	if !codeShape.MatchString(out.Code) {
		t.Fatalf("code %q does not match shape", out.Code)
	}
}

// Scenario: a resolved 302 carries a byte-equal Location, no JSON Content-Type,
// and a zero-length body (the JSON error helper must not touch the redirect path).
func TestSuccessResolveNoJSONBody(t *testing.T) {
	base := apiBase(t)
	const u = "https://example.com/ok-redirect"
	c := mint(t, base, u)
	resp, err := noRedirectClient().Get(base + "/" + c)
	if err != nil {
		t.Fatalf("GET /%s: %v", c, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("status = %d, want 302", resp.StatusCode)
	}
	if loc := resp.Header.Get("Location"); loc != u {
		t.Fatalf("Location = %q, want %q", loc, u)
	}
	if ct := resp.Header.Get("Content-Type"); ct == "application/json" {
		t.Fatalf("302 response carried Content-Type: application/json, want none")
	}
	body, _ := io.ReadAll(resp.Body)
	if len(body) != 0 {
		t.Fatalf("302 response body = %q, want zero-length", body)
	}
}

// Scenario: /healthz stays a plain-text probe (200, not application/json).
func TestHealthzStaysPlainText(t *testing.T) {
	base := apiBase(t)
	resp, err := http.Get(base + "/healthz")
	if err != nil {
		t.Fatalf("GET /healthz: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); ct == "application/json" {
		t.Fatalf("/healthz Content-Type = application/json, want a non-JSON plain-text probe")
	}
}
