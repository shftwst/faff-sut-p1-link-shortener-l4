# PRDR 0002 — Time-to-live expiry

- **Status:** Accepted
- **Provenance:** loop
- **Date:** 2026-08-19
- **Container:** link-shortener
- **PRD-goals:** ["an optional ttl is honoured on read"]

## Context

The PRD makes time-to-live an optional feature: a caller may set `ttl_seconds` when shortening, and an expired code must stop resolving. This is a smaller increment of user value than the core loop and depends on the read path existing, so it is sequenced after the core service. PRD goal served: an optional ttl is honoured on read.

## Decision

Accept an optional `ttl_seconds` on `POST /shorten`, store the expiry alongside the code, and honour it on read so an expired code resolves as not found.

## Scope

Covers: the optional `ttl_seconds` input on shorten; storing expiry; enforcing expiry on `GET /{code}` (an expired code returns 404). Excludes: background sweeping or deletion of expired rows (expiry is enforced on read), configurable default TTLs, and any change to the core mint or redirect behaviour.

## Definition of done

- `POST /shorten` accepts an optional integer `ttl_seconds` and stores the resulting expiry with the code.
- A code created with `ttl_seconds: 1`, read via `GET /{code}` at least 2 seconds later, returns 404.
- A code created without `ttl_seconds` continues to resolve with no expiry (no regression to the core redirect).
