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

// errorResponse is the structured body every client-facing error emits. Error is
// a stable machine-readable slug (snake_case) a client keys on; Message is a
// short, fixed human string per slug. Both are literals set at the call site and
// are never derived from caller input.
type errorResponse struct {
	Error   string `json:"error"`
	Message string `json:"message"`
}

// writeJSONError is the single place error bodies are formed, so every error path
// is byte-consistent. It sets the JSON content type, writes the status header
// BEFORE the body is encoded (so a mid-write failure can never revert the already
// sent status to 200 — the path fails closed on the error status), then encodes
// exactly one errorResponse. It performs exactly these two writes to w — no
// prefix/suffix write — and json.Encoder escapes every control byte, so with the
// literal-only code/message values no CR/LF can reach the wire (no response
// splitting). The encoder's error return is ignored exactly as the shipped
// 201-encode path ignores it.
func writeJSONError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(errorResponse{Error: code, Message: message})
}

func (a *API) shorten(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			writeJSONError(w, http.StatusRequestEntityTooLarge, "body_too_large", "request body too large")
			return
		}
		writeJSONError(w, http.StatusBadRequest, "invalid_request", "could not read request body")
		return
	}

	var req shortenRequest
	dec := json.NewDecoder(bytes.NewReader(body))
	if err := dec.Decode(&req); err != nil {
		// Includes a ttl_seconds of the wrong JSON type (e.g. a string).
		writeJSONError(w, http.StatusBadRequest, "invalid_json", "invalid JSON body")
		return
	}

	if !validSubmittedURL(req.URL) {
		writeJSONError(w, http.StatusBadRequest, "invalid_url", "invalid url")
		return
	}

	// Derive the TTL: a positive ttl_seconds sets the expiry; nil/zero/negative
	// means no expiry (nil passed through); a value above the ten-year cap is a
	// 400 (absurd/overflow-prone input).
	var ttl *int
	if req.TTLSeconds != nil {
		if *req.TTLSeconds > maxTTLSeconds {
			writeJSONError(w, http.StatusBadRequest, "ttl_too_large", "ttl_seconds too large")
			return
		}
		if *req.TTLSeconds > 0 {
			ttl = req.TTLSeconds
		}
	}

	c, err := a.store.Create(r.Context(), req.URL, ttl)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "internal", "internal error")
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
		writeJSONError(w, http.StatusNotFound, "not_found", "not found")
		return
	}

	target, found, err := a.store.Resolve(r.Context(), c)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "internal", "internal error")
		return
	}
	if !found {
		// Unknown or expired code: both resolve to found=false.
		writeJSONError(w, http.StatusNotFound, "not_found", "not found")
		return
	}

	// Defence in depth: a stored value must never inject response headers. The
	// value was control-byte-validated at mint, so on the normal path this
	// re-check passes and the raw (byte-for-byte) Location write is safe.
	if hasControlByte(target) {
		writeJSONError(w, http.StatusInternalServerError, "internal", "internal error")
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
