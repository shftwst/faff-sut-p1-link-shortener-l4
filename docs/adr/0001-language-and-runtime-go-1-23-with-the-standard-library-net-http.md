# ADR 0001 — Language and runtime: Go 1.23 with the standard library net/http

- **Status:** Proposed
- **Provenance:** loop
- **Date:** 2026-08-20
- **Issue:** gk-20260819-wng8an

## Context

The link-shortener service needs a language and runtime for its HTTP api before any product route can be written. The walking skeleton must come up healthy under docker-compose and answer `GET /healthz` with 200 within 60 seconds of `docker compose up`. Downstream epics add `POST /shorten`, `GET /{code}` (a 302 redirect), and TTL expiry, so the choice has to cover ordinary HTTP routing without pulling in a heavy framework. The candidates considered were Go 1.23 with stdlib net/http (static binary, tiny image, sub-second start), TypeScript on Node 20 (large ecosystem, but heavier image and slower cold start), and Python with a framework (fast to write, slower and heavier to run). The PRD lists "for example TypeScript on Node 20 or Go 1.22" as illustrative, deferring the actual language and runtime to the architecture step.

## Decision

Implement the api in Go 1.23 using the standard library net/http router, with no web framework. Build it as a single statically-linked binary in a minimal container image.

## Consequences

- The static single binary gives a minimal image and sub-second startup, so the 60-second healthz budget is met with wide margin.
- stdlib net/http covers every planned route (`/healthz`, `/shorten`, `/{code}`) without a framework dependency, so there is no framework version to track or upgrade.
- Every downstream epic registers its handlers on this same stdlib router; there is no framework-specific middleware or routing DSL to learn.
- Choosing minor version 1.23 over the PRD's illustrative 1.22 is not a divergence from a fixed requirement; the PRD explicitly deferred the runtime to this step.
