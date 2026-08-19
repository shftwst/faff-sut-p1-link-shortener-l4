# PRDR 0003 — End-to-end acceptance verification

- **Status:** Accepted
- **Provenance:** loop
- **Date:** 2026-08-19
- **Container:** link-shortener
- **PRD-goals:** ["an automated suite covers every acceptance scenario and passes"]

## Context

The PRD's final acceptance criterion is that an automated test suite covering every acceptance scenario passes, and its whole point is a service that is genuinely runnable and verifiable end to end. This project delivers that verifiability. It is sequenced last because it needs the core loop and TTL in place to exercise them. PRD goal served: an automated suite covers every acceptance scenario and passes.

## Decision

Provide an automated test suite that exercises the running service against all eight acceptance scenarios (including the restart-persistence and TTL-timing cases) and passes as a single green gate.

## Scope

Covers: an automated suite asserting all eight acceptance criteria against the running docker-compose stack, runnable in one command and green. Excludes: load or performance testing, security testing, and coverage of the non-goals (auth, custom aliases, analytics, UI, deduplication). Per-increment tests written inside the build epics are complementary; this project is the consolidated end-to-end gate.

## Definition of done

- An automated suite exists that covers every acceptance scenario in the PRD: 201 plus 7-char base62 code; 302 with byte-exact `Location`; unknown-code 404; distinct codes for repeat shortenings; `ttl_seconds: 1` yields 404 after 2 seconds; restart persistence; `GET /healthz` returns 200 within 60 seconds of `docker compose up`.
- The suite runs against the running stack and passes green.
