# ADR 0003 — Schema migration: versioned SQL migrations applied at startup

- **Status:** Proposed
- **Provenance:** loop
- **Date:** 2026-08-20
- **Issue:** gk-20260819-wng8an

## Context

The datastore schema will grow across epics (the mint epic adds the code table, TTL adds an expiry column). That evolution has to be deterministic, ordered, and reviewable, and it has to apply on the self-contained `docker compose up` path so the stack comes up ready to serve. The candidates were golang-migrate with versioned SQL files applied at api startup, an ORM's auto-migrate, and hand-run SQL.

## Decision

Manage the schema with golang-migrate using versioned SQL migration files, applied automatically at api startup before the api begins serving. At this epic the migration set may be a baseline no-op; the machinery is wired so downstream epics add their table migrations.

## Consequences

- Migrations are ordered and versioned, so schema state is deterministic and reproducible; applying an already-current schema is a no-op.
- Applying at startup keeps the `docker compose up` path self-contained: no separate migrate step for the operator to remember.
- Migrations run under the DDL-holding migration role (see ADR 0005), then the api serves under the no-DDL runtime role.
- Migration application uses bounded retry on transient errors only (Postgres still completing crash recovery); a non-transient error (bad SQL, version conflict) is terminal on first occurrence and the api does not begin serving.
- An ORM auto-migrate (opaque, harder to review) and hand-run SQL (not self-contained, easy to skip) were rejected.
