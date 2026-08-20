# ADR 0002 — Datastore: PostgreSQL 16 on a persistent named volume via pgx

- **Status:** Accepted
- **Provenance:** loop
- **Date:** 2026-08-20
- **Issue:** gk-20260819-wng8an

## Context

The PRD requires that short codes survive an api container restart and that a schema migration creates the storage table. That rules out an in-process or in-image store: persistence has to live in a separate service with its own durable storage, and there has to be a real relational migration seam. The candidates were PostgreSQL 16 as a separate compose service on a named volume, SQLite embedded in the api, and Redis.

## Decision

Use PostgreSQL 16 as the persistent datastore, running as its own docker-compose service backed by a named docker volume mounted at the data directory, accessed from Go via the pgx driver.

## Consequences

- A relational table on a persistent volume satisfies both PRD requirements: durable storage that survives an api restart, and a clear place for the schema migration to create the storage table.
- A named volume (not anonymous, not a host bind) makes durability across api container restarts explicit and inspectable (`docker volume inspect`).
- SQLite would tie persistence to the api container's filesystem and would not stand up the required two-service topology; Redis is a weaker fit for the relational "migration creates the storage table" requirement. Both were rejected.
- pgx is the standard Go Postgres driver and is used for both the migration-role and runtime-role connections.
- The api is gated on the datastore's compose healthcheck (`depends_on: condition: service_healthy`) so it never starts against an absent database.
