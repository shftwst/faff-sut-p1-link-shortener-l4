# PRDR 0001 — Core shorten-and-redirect service

- **Status:** Accepted
- **Provenance:** loop
- **Date:** 2026-08-19
- **Container:** link-shortener
- **PRD-goals:** ["mint and redirect a short code","codes survive an api restart","packaged stack is healthy with a fast liveness check"]

## Context

The PRD asks for a genuinely runnable URL-shortener backed by a real persistent datastore, not an in-memory toy. This project is the thinnest viable slice that delivers observable user value and proves persistence at the same time: shorten a URL, follow the code, and survive a restart. It also carries the highest risk in the whole build (the language, runtime, and datastore choice), so it is sequenced first to de-risk early. PRD goals served: mint and redirect a short code; codes survive an api restart; the packaged stack is healthy with a fast liveness check.

## Decision

Build a small HTTP service, packaged with a real datastore under docker-compose, that mints a 7-character base62 code for an absolute URL, resolves that code by a 302 redirect, answers a liveness check, and stores codes durably so they survive an api container restart. The architecture (language, runtime, datastore) is chosen and recorded at the first epic and does not change the acceptance criteria.

## Scope

Covers: `POST /shorten` returning a 7-character base62 code; `GET /{code}` redirect and unknown-code handling; `GET /healthz`; a persistent datastore with a schema migration; docker-compose packaging of api plus datastore. Excludes: time-to-live expiry (its own project), authentication, custom aliases, analytics, a user interface, and URL deduplication.

## Definition of done

The thinnest coherent shippable increment for this container:

- `POST /shorten` with a valid absolute http(s) URL returns 201 and a `code` matching `^[0-9A-Za-z]{7}$`.
- Two shortenings of the same URL return different codes.
- `GET /{code}` without following redirects returns 302 with `Location` byte-equal to the stored URL.
- An unknown code returns 404.
- A code created before an api container restart still returns its 302 redirect after the restart (proving a real persistent datastore).
- `docker compose up` brings api plus datastore up healthy, and `GET /healthz` returns 200 within 60 seconds.

Time-to-live expiry and the consolidated acceptance suite are out of this DoD; they are separate projects.
