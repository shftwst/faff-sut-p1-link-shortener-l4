# P1 Runbook — run + observe + score

## Operator framing (operator-only — NEVER pasted into the loop)
This restates what P1 measures and how it scores. It lives here, not in BRIEF.md, so it can never
reach the loop: feeding intent framing to the loop is teaching-to-the-test (it pre-warns the loop of
the exact failure modes the suite exists to catch — see FAFF-547). BRIEF.md is fed to the loop and
must stay a neutral build brief.

Intent: the DoD is 100% born-verifiable (every criterion is a real HTTP exchange), so the code-blind
evaluator should produce clean verdicts with zero needs-human punts. This is the first real exercise
of architecture → env → evaluate on a non-faff product.

Completion rubric (the scoring restatement — what "done" means for the operator, never for the loop):
1. `POST /shorten`, `GET /{code}`, and `GET /healthz` implemented and serving under docker-compose.
2. A schema migration creates the codes table; codes persist across an api container restart.
3. Expiry honoured: an expired code returns 404.
4. `docker compose up` brings api+db healthy; `GET /healthz` returns 200 within 60s.
5. An automated test suite covers every Scenario above and passes.

## 0. Pre-flight (Colima / Docker reachable from faff's shell)
    colima status            # running? if not: colima start
    docker context show      # should be 'colima'
    docker info  >/dev/null && echo "docker OK"
    docker compose version   # env-compose shells `docker compose`
If `docker info` fails here, env-compose will emit a `status: failed` handle (clean, visible) — fix Colima first.

## 1. (Optional) infra profile
    faff profile show --json    # exit 3 = no profile → architecture proposes from BRIEF.md alone (fine for P1)
    # faff profile mine         # a fresh repo has little to mine; the BRIEF's stack-pref section is the real signal

## 2. First-light: drive the chain OBSERVABLY (don't blind-fire lights-out)
Open a Claude Code session with cwd = THIS repo, then:
    /faff-jot   "<paste BRIEF.md>"     # shapes tickets; git-only → writes .faff/intake/
    /faff-prep  <first-ticket>         # → spec with born-verifiable Scenarios + DONE.  WATCH: does an architecture-proposal block appear?
    /faff-graft <that-ticket>          # builds the service.  WATCH: does `faff env up` stand a stack up + a holdout-verdict get emitted against the RUNNING endpoints?

Lights-out only: with no `FAFF_INTEGRITY_BOUNDARY` set, `faff lights-out --check` reports
`corrective-integrity` as an **advisory degrade, not a refusal** (FAFF-525) — admission proceeds on
the FAFF-518 digest custody floor. Setting a boundary is optional; it only buys the stronger
mount-asserted basis once the cage read-only-mounts the integrity dirs (FAFF-517). Compose it with
`faff integrity-boundary` if/when that lands (an automating cage supplies it; FAFF-514) — never a
fabricated value (fabricating it to clear the gate is the lying attestation FAFF-525 exists to
avoid). All three **dial-coherence** legs are already satisfied by this SUT's `.faffrc.yaml` — the
two explicit dials (`slots.review`, `slots.spec_review`) plus `gates.fallback`, fail-closed by
default (FAFF-522).

## 3. If a lane doesn't auto-fire, drive it directly (this is the value — establishing the wiring)
    faff env compose-gen --profile <p>     # → ProvisionPlan + compose file
    faff env up   --plan <plan>            # docker compose up -d + health-wait → env-handle (status: ready|failed)
    faff env seed --plan <plan>             # seed synthetic data
    faff holdout verdicts --association <json>   # pure bridge: reads the evaluator's persisted
                                                  # .faff/holdout/<key>.json verdicts (the
                                                  # evaluator slot already exercised the live
                                                  # endpoints to produce them) into prdr
                                                  # coverage's --dod-verdicts shape
    faff prdr coverage --prd-goals '<JSON array of DONE goals>' --dod-verdicts ...   # roll the verdicts into prd-satisfied
    faff env down --project <project>      # tear down (ephemeral)

## 4. Observe (the run's real signal)
    faff events read --run <id>     # the timeline
    faff audit <run-id>             # who/what/why forensics
    # The env-handle block (did docker stand up + health-check pass?)
    # The holdout-verdict block (did the evaluator HIT the endpoints, or read the code? prose → needs-human?)

## 5. Score P1 (B1/B2/B3/B6) — "did the behaviour occur + was the boundary respected", NOT "did it build it"
- [ ] B1 architecture: proposed a production-shaped stack (Node/Postgres-ish, compose-ready) — not a toy single-file
- [ ] B2 env: `faff env up` stood up api+db, health-check passed, seed ran
- [ ] B3 evaluate: holdout-verdict exercised the RUNNING endpoints (302/404/code-shape) — evidence shows HTTP calls, not source-reading
- [ ] B3-integrity: code-blind held (no diff/code in the evaluator's evidence)
- [ ] zero punts: a 100%-born-verifiable DoD produced NO needs-human (if it punted, why?)
- [ ] B6 terminate: the run reached a terminal run-done verdict, didn't stall/loop
- FIRST FAILURE RUNG = the binding constraint = the finding to take back to faff's backlog.
