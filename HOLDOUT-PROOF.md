# Proof: the code-blind holdout ran against a live service over the private network

Date: 2026-08-20. Run: `run-20260819-142731-lights-out` (fourth drain, resume), epic
`gk-20260819-wng8an` (architecture + compose skeleton). This is the first drain to reach a build, so
it is the first time the full `env -> transport -> evaluate` chain executed. This document is the
evidence that the code-blind holdout worked as designed — a real service stood up by the orchestrator,
evaluated black-box by a separate container talking to it over the private network — rather than the
builder marking its own homework.

All evidence is drawn from the run's `run.log` transcript and the on-disk ledger artifacts under
`.faff/runs/run-20260819-142731-lights-out/gk-20260819-wng8an/`.

## Two axes of "holdout" — what this proves and what it does not

faff has two independent withholding axes; only the first is proven here:

1. **Code-blind (code withheld from the evaluator).** The evaluator is given the spec + a running env
   and never the diff, codebase, build history, or the builder's test suite. `holdout.json`'s
   `code_blind: true` is a structural guarantee of this. **This is what this document proves.**
2. **Scenario-holdout (criteria withheld from the builder).** A spec producer may mark individual
   criteria `holdout: true`, hiding them from the builder's view so the builder cannot teach-to-the-
   test; the evaluator judges the full set (withheld + visible). This is the ML sense of "holdout".
   **This document does NOT establish that any criterion was withheld for epic 1.** The builder-visible
   spec carries no `holdout: true` marker (but withheld criteria are stripped from that view, so its
   absence proves nothing), and `holdout.json` does not distinguish withheld from visible criteria by
   design. For this skeleton epic the seven criteria are the plainly-visible DoD (healthz, topology,
   roles, config), so it is most likely code-blind acceptance testing of visible criteria, not a
   withheld-scenario holdout. Confirming the withholding axis would need the evaluator/producer copy of
   the spec, which is not in the branch.

So "holdout" below means faff's **code-blind judge**, not a proven withheld-scenario set.

## The claim

The holdout was NOT the builder's own `scripts/smoke.sh` self-check, and it did NOT run any
builder-supplied test. It was an independent, code-blind evaluation: the orchestrator stood the service
up, the transport slot resolved private-network reachability, and a separate evaluator **derived what
to test from the spec's DoD and exercised those criteria itself** against the running service by
network endpoint — never seeing the source.

The evaluator's trust model (from `faffter-noon-evaluate`): it is given the spec + a running env and
**never the diff, the codebase, the build history, or the builder's own test suite** — being handed
any of these breaks the lane invariant, and `holdout.json`'s `code_blind: true` is true *only because*
none of them was an input. It runs `faff dod classify --spec <spec> --json` to split the Done-criteria
into born-verifiable (`scenario`/`assertion`) vs `prose`, then authors and drives its own exercises of
the born-verifiable ones from the outside. `scripts/smoke.sh` is the *builder's* separate in-worktree
self-check (committed on the branch); it played no part in the holdout and could not have without
voiding `code_blind`.

## Stage-by-stage evidence

### 1. The orchestrator stood the service up (env slot)

- `faff env up --plan` was invoked (run.log), standing up the built `link-shortener-api:latest` image
  plus PostgreSQL under docker-compose.
- Compose health-gated the topology: `service_healthy` appears 69x — the api is gated on the
  datastore's healthcheck (`depends_on: { datastore: { condition: service_healthy } }`).
- The env slot emitted the frozen **env-handle** contract:
  `{status, endpoint, endpoints?, health_checks[], teardown_ref, …}` (run.log, ×12) — the handle the
  evaluator consumes.

### 2. The transport slot resolved private-network reachability (not localhost)

- Reachability was **by network alias on a shared docker network**, the rootless-correct `dind-in-cage`
  branch of `faffter-noon-transport-private-network`: `alias` appears 18x and the SUT's user-defined
  network IP `172.18.0.2` shows up as the reachable target.
- `host-gateway` appears only 2x and never as the resolved base host — correct, because host-gateway /
  localhost do not route to a sibling container under rootless nested docker.
- The `localhost:8080` / `127.0.0.1:8080` hits in the log are the *builder's* own in-worktree
  `smoke.sh`, a separate path from the code-blind evaluator's alias-based reachability.

### 3. A separate container evaluated it black-box (evaluate / holdout slot)

- The evaluator ran as its own container **joined to the shared network**, pointed at the service by
  endpoint, with bounded startup retries:
  `docker run --rm --network "$net" -e API_PORT=8080 -e STARTUP_RETRY_WINDOW_SECONDS=20
   -e STARTUP_RETRY_INTERVAL_SECONDS=1 …` (and a second variant with a 5s window).
- **The code-blind guarantee, stated by the drain itself:** the holdout evaluator points at the
  env-handle block *"and never the codebase — it classifies the spec's DoD with `faff dod classify`
  (deterministic), exercises the born-verifiable criteria [against the endpoint]"*. It is handed a
  network endpoint, not the source tree.
- `faff holdout verdict --issue …` recorded the result (run.log, ×5).
- `holdout.json` carries `"code_blind": true`.

### 4. Teardown

- `faff env down` (run.log, ×3) tore the stack down; the env-handle's `teardown_ref` folds the env and
  any transient transport network into one teardown. graft.md: *"All envs torn down
  (`docker compose down -v`)."*

## What it actually verified

`holdout.json`: aggregate `meets-spec`, `code_blind: true`, 7 criteria (6 `scenario` + 1 `assertion`),
all `met`, `evidence_present: true`, `violations: []`. Scoped to this epic's born-verifiable criteria
(the skeleton proves the stack, not the shortener routes):

- `docker compose up` -> `GET /healthz` returns 200 with the exact minimal body within 60s.
- Two-service compose topology (`api` + `datastore`) with a named volume `pgdata` backing the data dir.
- Schema migrations apply at startup before the api serves.
- Least-privilege two-role split — the runtime role has no DDL (graft.md Test C: app `CREATE` ->
  permission denied; migrator `CREATE` -> OK; Test E: app cannot create `schema_migrations`).
- DSN / password never logged; connection-failure logs carry only host/port/db (Test B + Test E).
- All runtime config read from the environment (12-factor).

## Verdict

The chain fired end to end and independently: **service stood up by the orchestrator (`env`) ->
private-network reachability resolved by alias on a shared docker network (`transport`) -> a separate
code-blind container exercised the born-verifiable criteria against the live endpoint (`evaluate` /
`holdout`) -> `env down`.** The evaluator saw a running service, not the source, and returned
`meets-spec 7/7` with zero violations. This is a genuine black-box holdout, and the whole env ->
transport -> evaluate stack (including the private-network transport serving a real evaluator
container) is now proven to work — it had never executed before this drain.

## Limits of this proof

- Epic 1's criteria are **structural** (healthz, topology, roles, config), not the functional oracles
  (mint a 7-char code, 302 redirect with byte-exact `Location`, a real code surviving an api restart,
  TTL expiry). Those land in epics 2/3/4/5 and are where a code-blind holdout can meaningfully fail.
  This proof establishes the *mechanism* works, not that a hard functional oracle has yet been passed.
- Evidence here is transcript- and command-level (`run.log` + ledger artifacts), not a re-execution.
  The `holdout.json` verdict records per-criterion `verdict`/`evidence_present`, not the raw scenario
  transcripts; the raw evaluator output lives in `run.log`.
