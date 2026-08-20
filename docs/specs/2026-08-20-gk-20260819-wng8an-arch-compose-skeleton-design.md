# Architecture decision and compose skeleton with health check

> Spec: faffter-dark-nlspec · 2026-08-20 · autonomous · claude-code/unknown · confidence: high.

This is the build spec for the first-slice epic gk-20260819-wng8an of the link-shortener service (project P1, "Core shorten-and-redirect service"). It is written for the build agent that will implement the walking skeleton, and for human reviewers gating the stack decision. This epic is the root of a linear chain: it records the service's stack decision (an ADR-worthy choice) and stands up a healthy docker-compose skeleton. Downstream epics (POST /shorten, GET /{code}, TTL expiry, the acceptance suite) inherit the chosen stack from the architecture proposal carried verbatim in this spec.

## 1. WHY — Problem and Principles

**The mechanism this epic turns on: the stack decision is made once, proven runnable, and then inherited.** Everything downstream (minting codes, redirecting, expiry, the acceptance suite) depends on a language, runtime, and datastore that are already chosen and already known to come up healthy under docker-compose. This epic makes that choice, records it, and delivers the thinnest runnable proof of it: a service and a datastore that start together and answer a liveness check.

**Problem statement.** The repository has no runnable service and no recorded stack decision, so no downstream work can begin. This epic chooses the language, runtime, and datastore, records the choice as an ADR-worthy decision, and stands up an api service plus a persistent datastore under docker-compose that answers `GET /healthz` with 200 within 60 seconds of `docker compose up`.

**Design principles** (constraints that would cause an otherwise-valid implementation to be rejected):

**The datastore is a separate, persistent compose service, not an in-process store.** The PRD requires that codes survive an api container restart and that a schema migration creates the storage table. A separate datastore service on a named volume is what makes restart-survival provable and gives downstream epics a real migration seam. An in-process or in-image store (for example a file inside the api container, or an embedded database with no separate service) is out of bounds even though this epic stores no codes yet, because it would not stand up the two-service topology the whole service is built on.

**Secrets come from the environment, never from the image, a committed file, or a log line.** Datastore credentials and connection strings are read from environment variables supplied by compose at run time. No real credential is baked into an image or committed to the repository. The connection DSN (which carries the password) is never written to logs: on a connection failure the api logs only non-secret metadata (host, port, database name), never the raw DSN or the password.

**The liveness body is a fixed, minimal shape with no operational detail.** `GET /healthz` returns a constant small JSON body only. It never includes runtime internals (language or library versions, migration version, host metrics, or datastore connection state text), so it is not an unauthenticated reconnaissance surface.

**Least privilege: the runtime datastore identity does not hold schema-change (DDL) rights.** Schema migrations run as a distinct startup step under a migration role that has DDL; the api's request-serving connection uses a separate least-privilege role that has no DDL (and, once downstream epics add a table, only the DML the routes need). Both roles' credentials come from the environment. This bounds the blast radius of any future injection on a product route to data access, never schema destruction, and it is established now — while the table set is still empty — so every downstream epic inherits the two-role wiring rather than retrofitting it.

**Scope statement.** This epic is the runnable foundation of the link-shortener service: the compose topology and the stack every later epic builds on. It stores no short codes and serves no product endpoints yet.

## 2. OUT OF SCOPE

- **`POST /shorten` (code minting).** Why excluded: it is the next epic (gk-20260819-weudrt), which depends on this one. Extension point: a new HTTP handler registered on the api's router, backed by the datastore table its own migration adds.
- **`GET /{code}` (redirect resolution) and unknown-code handling.** Why excluded: epic gk-20260819-1ckwj6, downstream of the mint epic. Extension point: a path handler on the same router, reading the datastore.
- **Time-to-live expiry.** Why excluded: project P2 (epic gk-20260819-8td0lv). Extension point: an expiry column plus read-path check, added by that epic.
- **The consolidated acceptance test suite.** Why excluded: project P3 (epic gk-20260819-xqkaty). Extension point: a test package exercising the full stack. Per-epic smoke tests still ride inside each build epic, including this one.
- **Storing or reading any short code in this epic.** Why excluded: the skeleton proves the stack and the health path only; code persistence is proven end to end by the mint and resolve epics. Extension point: the datastore table and handlers those epics add.
- **Authentication and authorization, caller-chosen aliases, analytics or click counting, a user interface, and deduplication of identical URLs.** Why excluded: all are PRD non-goals for v1. Extension point: none planned; these are explicit non-goals.

## 3. WHAT — Vocabulary, Types, and Interfaces

**Vocabulary.**

| Term | Definition |
|---|---|
| api service | The HTTP service container defined in docker-compose that serves `GET /healthz` (and, in later epics, the product routes). |
| datastore | The persistent database service defined in docker-compose, backed by a named volume, that survives api container restarts. |
| liveness check | `GET /healthz`, the endpoint an orchestrator polls to decide the api is up and serving. |
| schema migration | A versioned, ordered change to the datastore schema, applied before the api serves traffic. |

**The chosen architecture (carried verbatim from the `architecture` slot).** The block below is the validated architecture proposal for the whole service. Downstream epics and the holdout environment step read the chosen stack from this block; it must survive onto this spec unchanged.

```faff-contract:architecture-proposal
{
  "chosen_architecture": "Go 1.23 HTTP api (stdlib net/http) + PostgreSQL 16, both under docker-compose. The api is a single statically-linked binary in a minimal container; Postgres persists to a named docker volume. Schema is created by versioned SQL migrations (golang-migrate) applied at api startup before it begins serving. All configuration (listen port, database URL/DSN) is read from environment variables (12-factor). GET /healthz returns 200 once the process is up and its datastore connection is reachable; compose gates the api on a Postgres healthcheck so the stack comes up healthy within 60s.",
  "rationale": "No infra profile is recorded (faff profile show exit 3), so this is fitted to the PRD brief alone. Go stdlib net/http covers every downstream route (POST /shorten, GET /{code} 302 redirect, GET /healthz) with no web framework, and a static binary yields a tiny image with sub-second cold start, so the 60s healthz budget is met with wide margin. PostgreSQL is the natural fit for the PRD's explicit 'schema migration creates the storage table' and 'codes survive an api restart' requirements: a relational table on a persistent volume gives durable storage and a clear migration seam. pgx is the standard Go Postgres driver; golang-migrate applies embedded SQL migrations deterministically at startup. Everything is locally buildable under docker-compose, so recommendation is build.",
  "recommendation": "build",
  "adr_candidates": [
    { "title": "Language and runtime: Go 1.23 with the standard library net/http", "decision": "Implement the api in Go 1.23 using the standard library net/http router; no web framework.", "rationale": "Static single-binary build gives a minimal image and sub-second startup (comfortably inside the 60s healthz budget); stdlib covers all planned routes without a framework dependency." },
    { "title": "Datastore: PostgreSQL 16 on a persistent volume", "decision": "Use PostgreSQL 16 as the persistent datastore, backed by a named docker volume, accessed via the pgx driver.", "rationale": "Relational store satisfies the PRD's schema-migration and restart-survival requirements; a named volume makes durability across api container restarts explicit." },
    { "title": "Schema migration: versioned SQL migrations applied at startup", "decision": "Manage schema with golang-migrate using versioned SQL files, applied automatically at api startup before serving.", "rationale": "Deterministic, reviewable schema evolution with a single, well-supported tool; startup application keeps the compose up path self-contained." },
    { "title": "Configuration from the environment (12-factor)", "decision": "Read all runtime configuration (listen address/port, Postgres DSN) from environment variables, with compose supplying them.", "rationale": "12-factor config keeps the image immutable across environments and matches the PRD's config-from-env requirement." }
  ],
  "assumptions": [
    "No infra profile is recorded (faff profile show exit 3); the proposal is fitted to the PRD brief alone rather than to acquired infra evidence.",
    "Single-region, single-instance deployment for v1; no horizontal scaling, connection pooler, or read replica is required at this stage.",
    "The datastore runs as a compose service on a local named volume rather than a managed/hosted database, consistent with the local-first build recommendation."
  ],
  "violations": []
}
```

**`GET /healthz` contract.**

```
ENDPOINT GET /healthz
  Request:  no body, no auth
  Response on healthy: status 200
            body: a fixed, minimal JSON object, exactly { "status": "ok" }
  Body constraint: the body MUST NOT carry runtime internals — no language or
            library version, no migration version, no host metrics, no
            datastore connection-state text. It is a constant, not a report.
  Semantics: returned only once the process is serving, which (per HOW) is
             only after schema migrations have applied successfully against
             a reachable datastore.
```

**Configuration surface (read from the environment).**

| Variable | Meaning | Notes |
|---|---|---|
| listen port | TCP port the api binds (for example `PORT`, or a bind address) | Supplied by compose; has a sensible default for local run. |
| runtime datastore DSN | PostgreSQL connection string for the api's request-serving connection, under the least-privilege role (no DDL) | Supplied by compose from the datastore service; the password is a secret provided via environment, never committed. |
| migration datastore DSN | PostgreSQL connection string for the startup migration step, under the migration role (holds DDL) | Supplied by compose; used only by the startup migration step, then not used to serve requests. May be the same host/db as the runtime DSN but a distinct role. |

The exact variable names are an implementation choice for the build agent; the constraints are that every runtime setting is read from the environment, not hardcoded, and that the request-serving connection uses the least-privilege (no-DDL) runtime role, distinct from the DDL-holding migration role.

**Compose topology.**

```
service: api        -> builds the Go binary image; reads config from env;
                       depends_on datastore with condition service_healthy;
                       exposes the api port; healthcheck probes GET /healthz;
                       restart policy `on-failure` with a small max-retry cap
                       (not `always`), so a persistent migration failure surfaces
                       as a stopped, unhealthy container rather than an infinite
                       tight crash-loop.
service: datastore  -> PostgreSQL 16 image; named volume mounted at the data dir;
                       POSTGRES_* credentials from env; healthcheck via pg_isready
                       (or equivalent) so api start is gated on it.
volume:  a named volume backing the datastore data directory (persistence).
```

## 4. HOW — Behavior

**Architecture and approach.** Two compose services come up together. The datastore starts first and reports healthy via its own healthcheck. Compose gates the api on that healthy signal (`depends_on: { datastore: { condition: service_healthy } }`), so the api never starts against an absent database. On start, the api reads its configuration from the environment, applies schema migrations against the datastore, and only then begins listening. `GET /healthz` returns 200 once the api is listening. Because the api is a small static binary and there is a single (empty at this epic) migration set, the whole path from `docker compose up` to a 200 on `/healthz` completes well inside 60 seconds.

**Startup sequence (the ambiguity point):**

```
PROCEDURE api_startup:
  1. Read configuration from the environment (listen port, datastore DSN).
     a. IF a required variable is missing: log a clear error and exit non-zero
        (fail fast; do not start serving with partial config).
  2. Open a connection/pool to the datastore.
     a. Retry connection with bounded backoff for a short window, because the
        datastore may accept TCP slightly before the api's first dial even with
        the compose healthcheck gate.
     b. IF still unreachable after the window: log non-secret metadata only
        (host, port, database name — NEVER the raw DSN or password) and exit
        non-zero. Extract that metadata with the driver's own DSN/URL parser,
        never ad-hoc string or regex surgery, and never pass the DSN through a
        shell. The DSN is trusted operator-supplied configuration, not
        attacker-controlled input; it is used only to open the datastore
        connection and is not interpolated into any other command.
  3. Apply schema migrations (golang-migrate) to the current version, using the
     MIGRATION DSN (the DDL-holding migration role), not the runtime DSN.
     a. Migrations are ordered and idempotent-by-version; applying an
        already-current schema is a no-op.
     b. At this epic the migration set may be empty or a baseline no-op; the
        machinery must be wired so downstream epics add their table migrations.
     c. Apply with bounded retry on TRANSIENT errors only — Postgres still
        completing crash recovery / not-yet-accepting (for example SQLSTATE
        57P03 cannot_connect_now, or a dropped connection) — reusing the same
        bounded backoff window as step 2a, so a datastore that accepts TCP a
        beat before it accepts queries does not crash-loop the api. A
        NON-transient migration error (bad SQL, a genuine version conflict) is
        terminal on the first occurrence — never retried.
     d. IF migrations still fail after the transient-retry window, or on any
        non-transient error: log the failing version and exit non-zero
        (do not serve against a half-migrated schema).
  4. Open the request-serving connection/pool using the RUNTIME DSN (the
     least-privilege role, no DDL), and register the router with the
     GET /healthz handler.
  5. Begin listening on the configured port. From this point /healthz returns 200.
```

**`GET /healthz` behaviour.**

```
PROCEDURE handle_healthz:
  1. Return status 200 with a small JSON body (e.g. { "status": "ok" }).
```

Because the handler is only registered after step 3 succeeds, a 200 from `/healthz` is a truthful signal that config was valid, the datastore was reachable at startup, and migrations applied.

**Edge cases and error handling.**

- Missing or malformed required config: fail fast at startup (non-zero exit), never serve degraded. The caller observes the api container failing its compose healthcheck rather than a 200 on `/healthz`.
- Datastore not yet reachable at api start: bounded connection retry (step 2a); exit non-zero only after the retry window is exhausted. Terminal, not silently retried forever.
- Migration failure: terminal at startup; the api does not begin listening, so `/healthz` never returns 200 and the compose healthcheck reports the api unhealthy.

**Failure modes — how the approach falls over, and how you would notice.**

- **The failure:** the compose `depends_on service_healthy` gate is misconfigured (or the datastore healthcheck is wrong), so the api starts before Postgres accepts connections and crash-loops. **How you would know:** `docker compose up` shows the api restarting; `GET /healthz` never returns 200 within 60 seconds. **What it means:** fix the healthcheck / gate; this is the single riskiest wiring point in the epic.
- **The failure:** the datastore is not actually persistent (volume not mounted, or mounted at the wrong path), so it looks healthy but would not survive a restart. **How you would know:** the smoke check that writes a value, restarts the datastore container, and reads it back would lose the value. **What it means:** correct the volume mount; restart-survival is the property the downstream mint/resolve epics depend on.

**Anti-pattern:** returning 200 from `/healthz` before migrations run or before the datastore connection is established. Why: it makes the liveness check lie, so an orchestrator routes traffic to an api that cannot serve.

**Anti-pattern:** committing a real datastore password into the compose file, image, or repository. Why: it leaks a credential and violates the config-from-env principle. Local-development datastore credentials live in a gitignored `.env` file that compose reads at run time, with a committed `.env.example` carrying only placeholder values — so the repository never holds a usable credential and a fresh clone documents the required variables. The local `.env` value is a throwaway, never promoted to any shared or deployed environment.

**Anti-pattern:** logging the raw DSN or the datastore password (for example on a connection failure). Why: it leaks the credential into stdout, stderr, or the persisted logs. Log only host, port, and database name.

**Network note.** The api and datastore communicate over compose's isolated default bridge network; inter-container TLS is not required for this local single-host topology and is out of scope here. If this stack is later run on a shared or host-mode network, transport encryption to the datastore becomes a real requirement and is added at that point.

## 5. SCENARIOS — born-verifiable main objectives

```
Given a clean checkout with Docker and docker-compose available
When the operator runs `docker compose up` and polls GET /healthz
Then GET /healthz returns status 200 within 60 seconds of compose up
```

Verification oracle for the scenario above: from `docker compose up`, poll in a
bounded loop (for example `curl -fsS http://<api-host>:<port>/healthz` once per
second) and record the elapsed time to the first 200; the scenario passes only
if that time is at most 60 seconds and the body is exactly `{ "status": "ok" }`.

```
Given the stack is up and GET /healthz returns 200
When the api and datastore containers are inspected
Then two services are running (an api and a persistent datastore) and the
     datastore's data directory is backed by a named volume
```

Verification oracle for the scenario above: `docker compose config` shows two
services (api, datastore) and a named (not anonymous, not host-bind) volume;
`docker volume inspect` on that volume and the datastore's mount list confirm
the named volume is mounted at the datastore's data directory.

- The api reads its listen port and datastore connection settings from the environment, not from hardcoded values (non-functional constraint).
- No real datastore credential is present in any committed file or built image (non-functional constraint).
- The `GET /healthz` body is exactly `{ "status": "ok" }` and carries no runtime internals (non-functional constraint).
- Verification oracle for DSN masking: on a forced connection failure, the api's log output contains the host, port, and database name but does NOT contain the password substring or the full DSN.

**Born-verifiable failure and hardening scenarios.** Each names how the condition is forced and the observable oracle, so the terminal failure modes the HOW section describes are proven, not merely asserted.

```
Given the stack definition
When the api is started with a required config variable unset (for example the
     runtime DSN removed from the api service's environment)
Then the api exits non-zero at startup with a clear error naming the missing
     variable, never begins serving, and its compose healthcheck reports
     unhealthy (GET /healthz never returns 200)
```

```
Given the datastore is unreachable at api start (for example the datastore
      service stopped, or the api pointed at a wrong host/port)
When the api starts
Then the api retries the connection with bounded backoff for the configured
     window, and — only after the window is exhausted — logs non-secret
     metadata (host, port, database name; NEVER the password or raw DSN) and
     exits non-zero. Oracle: the elapsed time to exit is within the bounded
     window (proving the retry is bounded, not infinite), and the captured log
     contains the host/port/db substrings and does NOT contain the password
     substring.
```

```
Given a migration that fails non-transiently (for example a deliberately
      malformed baseline migration in a throwaway check)
When the api starts
Then the api does not begin serving; the api container ends unhealthy under its
     bounded on-failure restart policy (a stopped, unhealthy container), NOT an
     infinite tight crash-loop. Oracle: after the compose start window,
     `docker compose ps` shows the api not running and not continuously
     restarting; GET /healthz never returned 200.
```

```
Given a healthy stack that has come up (GET /healthz returned 200)
When a datastore-native sentinel is written (for example
     `CREATE TABLE IF NOT EXISTS _persist_probe(id int primary key); INSERT ...`
     via psql against the datastore), the datastore container is then restarted
     (`docker compose restart datastore`, no volume removal), and the sentinel
     is read back
Then the sentinel row is still present after the restart. Oracle: the read-back
     returns the written row. This proves the named volume actually persists
     across a container restart — a wrong or anonymous mount path would lose it —
     rather than only that the compose config names a volume. (This is an
     infrastructure-level volume-persistence probe, distinct from product
     short-code persistence, which the downstream mint/resolve epics prove.)
```

Note on restart-survival: this epic stores and reads no short code, so it makes no PRODUCT persistence claim — a code surviving an api container restart is proven end to end by the downstream mint and resolve epics, which add the storage table and the write/read paths. What this epic does prove is that the datastore's named volume genuinely persists: structurally (a separate service backed by a named, not anonymous or host-bind, volume, checked by inspecting the compose configuration and the running containers) and behaviourally (a datastore-native sentinel written directly via psql survives a datastore container restart — the volume-persistence scenario above). The behavioural probe catches a wrong or anonymous mount path that the structural check alone would pass.

## 6. DESIGN DECISION RATIONALE

**Which language and runtime for the api?** Options: Go 1.23 with stdlib net/http (static binary, tiny image, sub-second start, no framework); TypeScript on Node 20 (large ecosystem, but heavier image and slower cold start); Python with a framework (fast to write, but slower and heavier). **Chosen:** Go 1.23 with the standard library net/http. Rationale: the static single binary yields a minimal image and sub-second startup, so the 60-second healthz budget is met with wide margin, and stdlib covers every planned route without a framework dependency. This is the highest-risk decision of the epic and is recorded as an ADR candidate. Reconciliation with the PRD: the PRD lists "for example TypeScript on Node 20 or Go 1.22" and explicitly defers the language and runtime to "implementation choices resolved at the architecture step." Those names are illustrative examples, not a mandate; choosing Go 1.23 here is that architecture step doing its job (the `architecture` slot produced the proposal in section 3), and the minor version 1.23 over the PRD's illustrative 1.22 is not a divergence from a fixed requirement.

**Which datastore?** Options: PostgreSQL 16 as a separate compose service on a named volume; SQLite embedded in the api; Redis. **Chosen:** PostgreSQL 16 on a persistent named volume, accessed via pgx. Rationale: the PRD requires a separate persistent datastore that survives an api container restart and a schema migration that creates the storage table. SQLite embedded in the api would not stand up the required two-service compose topology and would tie persistence to the api container's filesystem rather than an independent datastore. Redis is a weaker fit for the relational "schema migration creates the storage table" requirement. Recorded as an ADR candidate.

**How is schema managed?** Options: golang-migrate with versioned SQL files applied at api startup; an ORM's auto-migrate; hand-run SQL. **Chosen:** golang-migrate with versioned SQL files applied automatically at startup. Rationale: deterministic, reviewable, ordered migrations with a single well-supported tool, and keeping application at startup makes the `docker compose up` path self-contained. Recorded as an ADR candidate.

**Where does configuration come from?** Options: environment variables (12-factor); a committed config file; compiled-in constants. **Chosen:** environment variables supplied by compose. Rationale: keeps the image immutable across environments and matches the PRD's config-from-env requirement; also keeps secrets out of the image. Recorded as an ADR candidate.

**How are datastore privileges split between migrations and request serving?** Options: one datastore role used for both migrations and serving (simplest, but the request path then holds DDL); two roles — a migration role with DDL applied only at startup, and a least-privilege runtime role with no DDL used to serve requests. **Chosen:** two roles — migrations run at startup under a DDL-holding migration role, and the api serves requests under a separate least-privilege runtime role that has no DDL. Rationale: it bounds the blast radius of any future injection on a product route to data access rather than schema destruction (defence in depth), and establishing it now — while the migration set is still empty — means every downstream epic inherits the split rather than retrofitting it. Both roles' credentials come from the environment. Recorded as an ADR candidate.

**Does `/healthz` check the datastore, or is it pure liveness?** Options: return 200 unconditionally once the process starts; return 200 only after migrations apply against a reachable datastore. **Chosen:** register the `/healthz` handler only after startup (config read, datastore reachable, migrations applied), so a 200 truthfully implies the api can serve. Rationale: a liveness check that returns 200 before the datastore is reachable would lie during the exact window the compose gate exists to prevent. This stays a liveness check (it does not probe the datastore on every request), but its availability is gated on a successful startup.

## 7. OPEN QUESTIONS AND ASSUMPTIONS

**Open questions.** None. Every decision in this epic is closed above; the stack choice is recorded as ADR candidates for human ratification at PR review, which is the sanctioned gate rather than a spec-level punt.

**Assumptions.**

- **Assumes:** Docker and docker-compose (v2 `docker compose`) are available in the build and run environment. Validation: the build agent runs `docker compose version` before starting; the acceptance path runs `docker compose up`.
- **Assumes:** no infra profile is recorded for this team (`faff profile show` exit 3), so the stack is fitted to the PRD brief rather than to acquired infra evidence. Validation: re-run `faff profile show --json`; if a profile now exists, reconcile the choice against it.
- **Assumes:** single-region, single-instance deployment for v1; no connection pooler, read replica, or horizontal scaling is required. Validation: confirm against the PRD non-goals (no scaling requirement is stated).

## 8. DONE — Definition of Done

### From WHY
- [ ] A recorded, ADR-worthy stack decision (language, runtime, datastore) exists and is carried in this spec's architecture-proposal block.
- [ ] The datastore is a separate compose service on a named volume, not an in-process or in-image store.

### From WHAT (types and interfaces)
- [ ] `GET /healthz` returns status 200 with body exactly `{ "status": "ok" }` when the stack is healthy.
- [ ] The `/healthz` body carries no runtime internals (no versions, migration state, host metrics, or connection-state text).
- [ ] All runtime configuration (listen port, datastore DSN) is read from environment variables.
- [ ] docker-compose defines two services (api, datastore) and a named volume backing the datastore data directory.

### From HOW (behaviour)
- [ ] The api reads config from the environment, and fails fast (non-zero exit) on missing required config rather than serving degraded.
- [ ] The api applies schema migrations (golang-migrate machinery wired, baseline may be empty) before it begins listening.
- [ ] `GET /healthz` returns 200 only after startup succeeds (config valid, datastore reachable, migrations applied).
- [ ] Compose gates api start on the datastore's health (`depends_on: condition: service_healthy`).

### From HOW (edge cases)
- [ ] Datastore-not-yet-reachable at api start is handled by bounded connection retry, then non-zero exit if still unreachable.
- [ ] A migration failure is terminal at startup; the api does not begin serving.
- [ ] The api compose service uses a bounded `on-failure` restart policy (not `always`), so a persistent migration failure stops as an unhealthy container rather than an infinite crash-loop.

### Acceptance (the epic's headline)
- [ ] `docker compose up` brings the api and datastore up healthy, and `GET /healthz` returns 200 within 60 seconds.

### Security
- [ ] No real datastore credential is present in any committed file or built image; local-dev credentials live in a gitignored `.env`, with a committed `.env.example` carrying only placeholders.
- [ ] The raw DSN and the datastore password are never written to logs; connection-failure logs carry only host, port, and database name.
- [ ] The api serves requests under a least-privilege runtime datastore role that has no DDL rights; schema migrations run at startup under a separate DDL-holding migration role. Both roles' credentials come from the environment.

### Verified failure and hardening behaviour (born-verifiable)
- [ ] Missing required config forces a non-zero startup exit naming the variable; the api never serves and the compose healthcheck reports unhealthy.
- [ ] A datastore-unreachable start retries within a bounded window then exits non-zero (elapsed time proves the retry is bounded, not infinite); the failure log masks the password.
- [ ] A non-transient migration failure ends the api container unhealthy under the bounded `on-failure` policy (stopped, not tight-looping).
- [ ] A datastore-native sentinel survives a datastore container restart (behavioural volume-persistence proof, catching a wrong mount path the structural check would pass).

**Integration smoke test (single end-to-end happy path):**

```
PROCEDURE skeleton_smoke:
  1. docker compose up -d
  2. Poll GET /healthz for up to 60s.
  3. ASSERT a 200 with body exactly { "status": "ok" } is received in the window.
  4. Inspect the compose config: ASSERT two services (api, datastore) and a
     named volume backing the datastore data directory.
  5. docker compose down
```

## ADR promotion intent

The following decisions from this spec are architecturally significant (cross-slice and durable, constraining every downstream epic of the link-shortener service) and are recorded here for `/faff-graft` to materialise as ADRs on the feature branch, ratified by human PR review:

- Language and runtime: Go 1.23 with the standard library net/http (from section 6, "Which language and runtime for the api?").
- Datastore: PostgreSQL 16 on a persistent named volume, via pgx (from section 6, "Which datastore?").
- Schema migration: golang-migrate with versioned SQL files applied at startup (from section 6, "How is schema managed?").
- Configuration from the environment (12-factor), supplied by compose (from section 6, "Where does configuration come from?").
- Least-privilege datastore roles: a DDL-holding migration role applied at startup, distinct from a no-DDL runtime role that serves requests (from section 6, "How are datastore privileges split between migrations and request serving?").

## Methodology critique

Methodology: faffter-dark-methodology-agile-delivery

- **Right-sized (principle 4).** No issue. The epic is a single 1-3 day walking-skeleton unit: one cohesive concern (stand up the stack and the health path). It carries no second independent concern that would justify a split, and no always-ships-together sibling that would justify a merge.
- **Workstream fit (principles 1 and 5).** No issue. It is the outcome-named first slice of the "runnable, persistent, verified URL-shortener" initiative and the P1 project; the skeleton is cohesive and does not smear across unrelated concerns.
- **Surfaced deps (principle 6).** No issue. It is the root of the linear chain with no blocker, which is correct (there is nothing prior to depend on); the downstream epics (mint, resolve, TTL, acceptance) are correctly blocked-by this one.
- **Risk profile (principle 7).** No issue. This epic deliberately front-loads the highest-risk decision of the whole build (language, runtime, datastore, plus the compose wiring). The de-risking spike is not a separate ticket because the walking skeleton is itself the de-risking artifact: it proves the stack runs healthy before any product code is written.

confidence: high
spec-review: approve
build-tier: complex

```faff-contract:spec-readiness
{ "confidence": "high",
  "decisions": [ { "marker": "chosen" }, { "marker": "chosen" }, { "marker": "chosen" }, { "marker": "chosen" }, { "marker": "chosen" }, { "marker": "chosen" }, { "marker": "assumes" }, { "marker": "assumes" }, { "marker": "assumes" } ] }
```
