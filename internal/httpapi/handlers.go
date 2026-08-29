// Package httpapi wires the three HTTP routes: POST /shorten, GET /{code},
// GET /healthz, using the Go 1.22 net/http ServeMux method+pattern router.
package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shftwst/link-shortener/internal/store"
)

// maxBodyBytes caps the POST /shorten request body so an unauthenticated caller
// cannot exhaust memory with an unbounded body.
const maxBodyBytes = 8 << 10 // 8 KiB

// maxTTLSeconds bounds ttl_seconds at ten years. A value above this is rejected
// with 400 — it rejects absurd/accidental input (a millisecond value, a fuzzer
// number) rather than minting a link that outlives any sensible horizon.
const maxTTLSeconds = 315360000 // ten years

// codeShape is the resolve-time path-segment gate. The Go 1.22 {code} wildcard
// matches any single segment, so shape validation is the handler's job.
var codeShape = regexp.MustCompile(`^[0-9A-Za-z]{7}$`)

// API holds the handler dependencies.
type API struct {
	store *store.Store
	pool  *pgxpool.Pool
}

// New builds an API over a store and the pool (the pool is used for the healthz ping).
func New(st *store.Store, pool *pgxpool.Pool) *API {
	return &API{store: st, pool: pool}
}

// Handler returns the wired router.
func (a *API) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /shorten", a.shorten)
	mux.HandleFunc("GET /healthz", a.healthz)
	mux.HandleFunc("GET /{code}", a.resolve)
	return mux
}

type shortenRequest struct {
	URL string `json:"url"`
	// TTLSeconds, when present and positive, sets the link's expiry. A wrong JSON
	// type is a 400 at decode; nil/zero/negative means no expiry; a value above
	// maxTTLSeconds is a 400.
	TTLSeconds *int `json:"ttl_seconds"`
}

func (a *API) shorten(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "could not read request body", http.StatusBadRequest)
		return
	}

	var req shortenRequest
	dec := json.NewDecoder(bytes.NewReader(body))
	if err := dec.Decode(&req); err != nil {
		// Includes a ttl_seconds of the wrong JSON type (e.g. a string).
		http.Error(w, "invalid JSON body", http.StatusBadRequest)
		return
	}

	if !validSubmittedURL(req.URL) {
		http.Error(w, "invalid url", http.StatusBadRequest)
		return
	}

	// Derive the TTL: a positive ttl_seconds sets the expiry; nil/zero/negative
	// means no expiry (nil passed through); a value above the ten-year cap is a
	// 400 (absurd/overflow-prone input).
	var ttl *int
	if req.TTLSeconds != nil {
		if *req.TTLSeconds > maxTTLSeconds {
			http.Error(w, "ttl_seconds too large", http.StatusBadRequest)
			return
		}
		if *req.TTLSeconds > 0 {
			ttl = req.TTLSeconds
		}
	}

	c, err := a.store.Create(r.Context(), req.URL, ttl)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]string{"code": c})
}

func (a *API) resolve(w http.ResponseWriter, r *http.Request) {
	c := r.PathValue("code")
	if !codeShape.MatchString(c) {
		// Malformed path segment: 404 without a database query.
		http.NotFound(w, r)
		return
	}

	target, found, err := a.store.Resolve(r.Context(), c)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	if !found {
		http.NotFound(w, r)
		return
	}

	// Defence in depth: a stored value must never inject response headers. The
	// value was control-byte-validated at mint, so on the normal path this
	// re-check passes and the raw (byte-for-byte) Location write is safe.
	if hasControlByte(target) {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	// Write the Location header verbatim (no normalisation/escaping) so it is
	// byte-for-byte the submitted URL, then 302.
	w.Header().Set("Location", target)
	w.WriteHeader(http.StatusFound)
}

func (a *API) healthz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	if err := a.pool.Ping(ctx); err != nil {
		http.Error(w, "unhealthy", http.StatusServiceUnavailable)
		return
	}
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, "OK")
}

// validSubmittedURL enforces: no raw control byte (0x00-0x1F or 0x7F) anywhere,
// a scheme of http or https, and a non-empty host.
func validSubmittedURL(s string) bool {
	if s == "" {
		return false
	}
	if hasControlByte(s) {
		return false
	}
	u, err := url.Parse(s)
	if err != nil {
		return false
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return false
	}
	if u.Host == "" {
		return false
	}
	return true
}

func hasControlByte(s string) bool {
	for i := 0; i < len(s); i++ {
		b := s[i]
		if b <= 0x1f || b == 0x7f {
			return true
		}
	}
	return false
}
