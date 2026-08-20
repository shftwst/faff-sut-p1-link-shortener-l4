# ADR 0005 — Least-privilege datastore roles: DDL migration role distinct from no-DDL runtime role

- **Status:** Proposed
- **Provenance:** loop
- **Date:** 2026-08-20
- **Issue:** gk-20260819-wng8an

## Context

Downstream epics will serve product routes (`/shorten`, `/{code}`) that read and write the datastore based on request input. If the request-serving connection also holds schema-change (DDL) rights, any future injection on a product route could destroy or alter the schema, not just touch data. The choice is between one datastore role used for both migrations and serving (simplest) and two roles: a migration role with DDL, and a least-privilege runtime role without it. Establishing the split now, while the table set is still empty, means every downstream epic inherits it rather than retrofitting it.

## Decision

Split datastore privileges into two roles, both with credentials supplied from the environment:

- a **migration role** that holds DDL, used only by the startup migration step; and
- a **runtime role** with no DDL rights, used by the api's request-serving connection (and, once tables exist, granted only the DML the routes need).

## Consequences

- The blast radius of any future injection on a product route is bounded to data access, never schema destruction (defence in depth).
- Every downstream epic inherits the two-role wiring; there is no later migration to retrofit least privilege.
- The startup sequence uses the migration DSN for migrations (step 3) and the runtime DSN for the request-serving pool (step 4); the migration DSN is not used to serve requests.
- Both DSNs may point at the same host and database but resolve to distinct roles.
- The single-role option was rejected because it would leave DDL on the request path for the whole life of the service.
