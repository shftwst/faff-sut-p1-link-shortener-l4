# ADR 0004 — Configuration from the environment (12-factor)

- **Status:** Accepted
- **Provenance:** loop
- **Date:** 2026-08-20
- **Issue:** gk-20260819-wng8an

## Context

The api needs a listen port and datastore connection strings (DSNs), and those values differ between local development and any later deployment. The PRD requires configuration from the environment, and datastore credentials must never be baked into an image or committed to the repository. The candidates were environment variables (12-factor), a committed config file, and compiled-in constants.

## Decision

Read all runtime configuration (listen address/port, the runtime and migration Postgres DSNs) from environment variables, supplied by docker-compose at run time. Local-development credentials live in a gitignored `.env` file that compose reads, with a committed `.env.example` carrying only placeholder values.

## Consequences

- The image is immutable across environments; only the environment changes, matching the PRD's config-from-env requirement.
- Secrets stay out of the image and out of git: the repository never holds a usable credential, and a fresh clone documents the required variables via `.env.example`.
- A missing required variable is a fail-fast startup error (non-zero exit), never a degraded serve.
- The DSN is parsed only with the driver's own URL parser and is never logged or passed through a shell; connection-failure logs carry only host, port, and database name.
- A committed config file and compiled-in constants were rejected because both couple configuration (and, worse, secrets) to the artifact.
