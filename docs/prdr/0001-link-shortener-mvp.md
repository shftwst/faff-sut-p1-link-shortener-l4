# PRDR 0001 — Link-shortener MVP

- **Status:** Accepted
- **Provenance:** loop
- **Date:** 2026-08-17
- **Container:** link-shortener
- **PRD-goals:** A running service that mints a code for an absolute URL and redirects that code to the URL.,An optional time-to-live is honoured: an expired code stops resolving.,The packaged stack starts healthy and answers a liveness check quickly.,An automated test suite covers every acceptance scenario below and passes.

## Context

`docs/prd/link-shortener.md` asks for a small, production-shaped URL shortener backed by a real
persistent datastore, packaged to run under docker-compose, with a full acceptance suite. This
PRDR is the project-tier Definition of Done for the whole first slice (initiative: Durable link
shortening; project: Link-shortener MVP) decomposed by `/faff-plot --autonomous` into three
epics: Packaged persistent runtime, Shorten & resolve link API, Acceptance-proven release.

Known limitation: the PRD goal "Codes survive an api container restart, proving the datastore is
real rather than in-memory." contains an internal comma, which the PRD-goals citation field
cannot represent losslessly (the field parser splits citations on comma with no escaping) — it is
still delivered and tested (restart-survival is acceptance-criterion-bound below and in the
Packaged persistent runtime / Acceptance-proven release epics) but cannot be cited verbatim here
without corrupting the other citations. Flagged as a discovered-scope finding, not silently
dropped from scope.

## Decision

Ship the MVP as three sequenced epics, each independently mergeable, together satisfying every
PRD acceptance criterion:

1. Packaged persistent runtime — docker-compose stack (api + datastore), schema migration,
   env-driven config, `GET /healthz`.
2. Shorten & resolve link API — `POST /shorten`, `GET /{code}`, ttl expiry, structured JSON
   errors. Depends on (1).
3. Acceptance-proven release — the automated test suite proving every acceptance scenario below,
   including restart survival. Depends on (1) and (2).

## Scope

In scope: the P0 + P1 requirements and every acceptance criterion in `docs/prd/link-shortener.md`.
Out of scope (PRD non-goals): auth/authz, custom aliases, analytics/click counting, a UI,
dedup of identical URLs.

## Definition of done

- `POST /shorten` on a valid absolute http(s) URL returns 201 with `code` matching
  `^[0-9A-Za-z]{7}$`.
- `GET /{code}` without following redirects returns 302 with `Location` equal to the original URL
  byte for byte, for a live code.
- `GET /{code}` for a code never issued returns 404.
- `GET /{code}` for a code created with `ttl_seconds: 1`, polled >= 2s later, returns 404.
- The same URL submitted to `POST /shorten` twice yields two different `code` values.
- A code created before an api container restart still resolves (302 + correct `Location`) after
  the api container is restarted.
- `docker compose up` brings the stack to `GET /healthz` returning 200 within 60 seconds.
- An automated test suite exercises every scenario above and passes, run against the packaged
  stack.
