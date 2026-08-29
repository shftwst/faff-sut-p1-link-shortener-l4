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

// Scenario: mint returns 201 with a shaped code.
func TestMintReturns201AndShapedCode(t *testing.T) {
	base := apiBase(t)
	_ = mint(t, base, "https://example.com/hello")
}

// Scenario: resolve returns 302 with a byte-for-byte Location.
func TestResolveByteEqualLocation(t *testing.T) {
	base := apiBase(t)
	// Mixed case + query + fragment: proves no normalisation/re-serialisation.
	const submitted = "https://Example.COM/Path/To?x=1&y=2#Frag"
	c := mint(t, base, submitted)

	resp, err := noRedirectClient().Get(base + "/" + c)
	if err != nil {
		t.Fatalf("GET /%s: %v", c, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("resolve status = %d, want 302", resp.StatusCode)
	}
	if loc := resp.Header.Get("Location"); loc != submitted {
		t.Fatalf("Location = %q, want byte-equal %q", loc, submitted)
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
	admin, err := pgx.Connect(ctx, databaseURL(t))
	if err != nil {
		t.Fatalf("admin connect: %v", err)
	}
	defer admin.Close(ctx)

	dbName := fmt.Sprintf("migtest_%d_%d", time.Now().UnixNano(), rand.Intn(100000))
	if _, err := admin.Exec(ctx, `CREATE DATABASE `+pgx.Identifier{dbName}.Sanitize()); err != nil {
		t.Fatalf("create test database: %v", err)
	}
	defer func() {
		// Terminate lingering connections, then drop.
		_, _ = admin.Exec(ctx,
			`SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = $1`, dbName)
		_, _ = admin.Exec(ctx, `DROP DATABASE IF EXISTS `+pgx.Identifier{dbName}.Sanitize())
	}()

	freshDSN := replaceDBName(databaseURL(t), dbName)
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
