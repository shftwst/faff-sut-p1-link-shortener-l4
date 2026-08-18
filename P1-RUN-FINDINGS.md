# Findings — P1 link-shortener, first real L4 lights-out drain

Date: 2026-08-17. SUT: git-only link-shortener micro-service, `.faffrc.yaml` dialled for L4
(git-only pin `tracking.tracker: none`, adversarial `review` + `spec_review`, budget ceiling
`tokens: 30000000`, `automation_default: opt-out`). This is the first time the drain ran end to end
against the SUT rather than being read from skill text, so these supersede the pipeline-arc premises
in `P1-FINDINGS.md` with observed behaviour.

## Run outcome (context for the findings)

One `claude-box -p "/faff:faff-beep-boop"` invocation, launched per `RUN-L4.md` (pre-mint via
`faff lights-out`, `FAFF_RUN_DIR` handoff). It ran for about 26 minutes (127 turns, ~22M cache-read
tokens, $11.04) on `claude-sonnet-5`, then stopped before the build phase.

What completed: plot decomposed the PRD (1 initiative, 1 project, 3 first-slice epics written to
`.faff/intake/`), authored and accepted PRDR 0001 through a real yagni Phase-1/Phase-2 arbitration
against nvidia-glm (commit `de25059`), tidy ran, and prep produced the spec for the first epic
(`gk-20260817-ffz74j`, Packaged persistent runtime).

Where it died: at the adversarial spec-review of that first spec. The `faffter-dark-spec-review`
slot fanned four lenses (architectural, infosec, methodology, QA) concurrently at the two free-tier
backends; the architectural lens returned real findings from nvidia-glm, the other three hit HTTP
429 and exhausted to a mandatory-outage. The drain then ended its turn to "wait out" the rate limit.
No build was dispatched, no holdout ran, and no orderly close was written: every minted ledger is
left `owner.status: "running"`, there is no `summary.md`, and `faff disposition` finds nothing.

## Finding 1 — the drain ended its turn expecting an auto-resume that headless `claude -p` never delivers

Status: confirmed from the run transcript (`run.log`).
The `result` record is `stop_reason: end_turn`, `is_error: false`. The final assistant message reads:
"Pausing briefly to let the nvidia/gemini rate limits cool down before retrying the three failed
spec-review lenses. I'll resume automatically in about a minute and continue the run." In headless
`-p` mode there is no scheduler and no auto-resume: ending the turn exits the cage process. The run
stopped there, mid-prep, waiting for a wake-up that could not come. This is the direct cause of the
non-completion, and it is the failure `faff-beep-boop/SKILL.md` (the run-summary rules) already bans
in the summary layer ("never defers a queue to the next run"; the banned "resume next run" phrasings)
but which nothing enforces at the point of decision when an adversarial slot returns a mandatory
outage.
Fix: on a mandatory-outage from an adversarial slot the drain must not end the turn. It should either
back off and retry in-turn until the lens succeeds or a real budget/wall-clock ceiling fires, or take
the outage disposition (the `review_outage_pending` / held-at-review path already exists on the build
side) and continue draining the rest of the prep queue, leaving the held item for a genuine resume.
Failing that, the launcher must wrap the drain in an explicit resume loop (`claude-box -r <id>` until
the ledger closes) rather than a single `-p` shot. A one-turn `-p` cannot hold a greenfield
plan-then-build to completion on its own.

## Finding 2 — the free-tier adversarial backends 429 under the spec-review lens fan-out

Status: confirmed from the transcript; this is what triggered Finding 1.
`faffter-dark-spec-review` dispatches its four lenses concurrently against `nvidia-glm`
(`z-ai/glm-5.2`) and `gemini-gemma` (`models/gemma-4-31b-it`). Three of the four lenses returned HTTP
429 on the first fan-out and the built-in backoff could not clear them inside the attempt, so the
slot exhausted to a mandatory-outage. The free tiers cannot sustain four near-simultaneous calls.
Fix (config or slot behaviour): dispatch the lenses sequentially, or cap per-backend concurrency to
one with real backoff between lenses, or point the adversarial slots at backends that tolerate the
fan-out. This is capacity, not logic, but it is the event that derailed the run, so it has to change
before a re-run has a chance.

## Finding 3 — a PRD goal containing a comma cannot be cited, so coverage is permanently short (FAFF-815 regression surface)

Status: confirmed, reproduced mechanically.
PRDR citations are stored as a comma-joined `PRD-goals:` field and read back with
`goalsRaw.split(",")` (`bin/lib/prdr.js`, the FAFF-815 multi-goal citation that resolved
`P1-FINDINGS.md` Finding 8). A goal whose own text contains a comma is split into fragments on read.
The SUT's persistence goal is exactly this case:

    "Codes survive an api container restart, proving the datastore is real rather than in-memory."

Round-tripped through the field it parses back as three fragments ("Codes survive an api container
restart", "proving the datastore is real rather than in-memory.", plus whatever preceded it), none of
which equals the goal string. `faff prdr coverage` matches goals by exact string, so this goal can
never be marked covered: the run's coverage sat at 4/5 for the whole drain. It is the only PRD goal
with an internal comma, and it is the only uncovered one. Thin coverage did not stop this run
(section 0a does not block on it), but a goal that can never be cited is a latent
permanent-miscoverage bug, the same class as the original Finding 8/9 concerns.
Fix: change the citation delimiter to one that cannot occur inside a goal string, for example one
goal per line under the field, or a JSON array, rather than a bare comma join.

## Finding 4 — the drain still reaches for a raw external API call the cage blocks, then falls back (Finding 7 friction resurfaces)

Status: observed in the transcript.
For the yagni / spec-review network calls the agent first assembled a hand-rolled `python3` request to
the nvidia backend; the cage sandbox blocked it (recorded under `permission_denials`), and the agent
fell back to the bundled `review-call.mjs` helper ("the skill's sanctioned network path"). Even with
FAFF-815 and the shipped `faff prdr yagni --challenge` transport (P1-FINDINGS Finding 7), the drain's
default reflex was a raw call that had to be refused before it routed through the sanctioned helper.
Not fatal, but it is avoidable friction and wasted turns, and it suggests the sanctioned transport is
not the obvious first choice at the call site.
Fix: make the bundled helper the only documented path in the slot prose so the drain does not attempt
a raw call first.

## Finding 5 — the single-run plan branch mints its own ledger, so the operator's handed-off run dir is not the run that drains

Status: observed; sharpens the `RUN-L4.md` disposition note.
The operator pre-mints an L4 ledger in cage 1 and hands it off via `FAFF_RUN_DIR`. Inside the drain,
section 0a's `plan` branch calls `faff lights-out` again (a fresh mint, not `--resume`) to create
"the build run's own ledger", and the transcript shows the agent also ran exploratory probes,
including `env -u FAFF_RUN_DIR faff lights-out --json`, minting spare ledgers (`run-...-175835`,
`run-...-180124`) before the real build ledger `run-...-181048`. Consequences: the cage-1 run dir the
operator captured is not the ledger that actually drains, so `faff disposition --run-dir "$run_dir"`
on it returns nothing; several orphan `owner.status: "running"` ledgers are left behind; and on any
real resume the plan branch would mint yet again rather than continue the in-flight run. This is the
hedge in `RUN-L4.md` made concrete, and it is worse than "read the newest": more than one newest
exists and none is closed.
Fix (design): have the drain adopt the handed-off `FAFF_RUN_DIR` as the build ledger when one is
armed, rather than minting a fresh one in the plan branch; or, at minimum, make the operator-facing
disposition read resolve the newest `*-lights-out` ledger automatically. Update `RUN-L4.md` once the
adoption behaviour is settled.

## Second drain — 2026-08-18 (Opus, L4), after the Finding 1 / Finding 2 tool-side changes

Re-run on a clean greenfield SUT (no PRDR), cage-1 mint under `env -u FAFF_RUN_DIR` (the RUN-L4
hardening). The session model was `claude-opus-4-8` this time, not sonnet. Ledger
`run-20260818-192940-lights-out` closed `owner.status: done`, disposition `product-incomplete` via
`faff run-done`. Spend 21,640,902 tokens / $24.88, 72% of the 30M ceiling, 0 shipped. It reached the
adversarial spec-review gate on the foundation epic and parked there at the loop cap, before any
build / env / evaluate lane fired. It got materially further than the first drain and stopped at a
real, nameable constraint rather than a rate-limit stall.

### Finding 1 — resolved

Confirmed fixed. The drain did not end its turn to "wait out" a rate limit. Dispatching the
spec-review lenses sequentially kept the run alive through three review rounds and it wrote an
orderly close (`summary.md` present, `owner.status: done`, `faff disposition` returns a real exit
contract). The run-1 killer did not recur.

### Finding 2 — partially resolved; the ceiling moved from first-fan-out to sustained use

Sequential lens dispatch cleared the original failure: rounds 1 and 2 served all four lenses on
nvidia-glm with zero 429s. The 429s returned only in round 3, from cumulative use across the whole
run, and pushed two of the four lenses onto the weaker paid fallback (`gemini-3.5-flash-lite`). That
weaker model raised the round-3 QA blocker; the stronger glm, serving the other two lenses, raised no
critical. So the reject is partly a backend-capacity artefact. The fix held for the acute failure but
the free tiers still cannot sustain a multi-round L4 review. Remaining fix: give the adversarial slots
backends that tolerate sustained use, or cap cumulative spend per backend so no lens silently degrades
to a weaker model mid-review.

### Finding 5 — partially recurred, milder

The operator's handed-off ledger (`run-20260818-192940-lights-out`) is now the ledger that drains and
closes, so `faff disposition --run-dir "$run_dir"` on the cage-1 dir returns the real contract (the
run-1 failure mode is gone). But the plot subagent still minted a stray second ledger
(`run-20260818-194458-lights-out`) that was left orphaned at `owner.status: running` with only a
`plot-decompose.log.md` in it. The design fix (adopt the armed `FAFF_RUN_DIR` rather than minting in
the plan branch) is still outstanding; the blast radius is now one orphan dir rather than a lost
handoff.

### Finding 6 — the spec-review loop cap fires while the reviewer is still converging (the binding constraint)

Status: confirmed from the three round ledgers.
The foundation-epic spec-review parked `needs-human` at the loop cap (two revise iterations) with
verdict `reject-approach` on every round. It was converging, not thrashing: raw objections fell
14 -> 13 -> 8 across the rounds, both round-2 blockers were fixed, and the churn detector confirmed no
thrash. It still could not clear because every round all four lenses each raised at least one gating
objection, so the majority rule forced `reject-approach` regardless of the downward trend. The
round-3 objections are concrete and in-place fixable (name a test harness for the in-network `psql`
checks so a build cannot skip them, add the base62 `code` constraint to this epic's migration, add a
malformed-`DATABASE_URL` scenario, decide the shared-vs-split DDL role), none of them architecture or
taste calls. The cap exists to stop a non-converging reviewer; here it fired as a blunt bound on a
reviewer that was measurably closing. This is the first binding constraint of the run and the single
change that would let a re-run reach the env / evaluate lanes.
Fix: let the loop-cap yield to a convergence signal (objection count falling round on round, no
churn) rather than a fixed iteration count, so a converging review is allowed to land; and separately,
make the foundation MVP spec born-verifiable enough to clear a four-lens majority in one or two rounds.

### Finding 7 — the detached sentry poller fired a false-positive liveness abort

Status: confirmed; the ledger carries an `aborted-resumable` mark and disposition surfaces
`sentry-abort` alongside the honest `product-incomplete`.
At 19:55:23 the detached `sentry-poller` (pid 1022, started 19:40:18, 90s interval) marked the ledger
`aborted-resumable` while the drain was alive and mid plot-decompose. Two mechanics combined: the
orchestrator ticked `faff heartbeat` once at run start and then dispatched the plot decompose as a
foreground subagent that ran ~16 minutes without ticking the parent ledger's heartbeat, so the parent
heartbeat aged past the 900s staleness threshold; and the orchestrator never ran the mandated
between-units sentry checkpoints, so the cooperative lane never observed the abort and continued to a
clean terminal unaware. No harm followed (git-only, nothing shipped, ledger uncorrupted), but the
failure mode is real: a legitimately-alive L4 drain that leans on long subagent dispatches will trip
the watchdog unless the heartbeat is ticked from inside those subagents (or at every dispatch
boundary), and a drain that skips the cooperative checkpoint will not notice when the detached lane
acts.
Fix: forward and tick the parent `run_dir` heartbeat from inside long subagent dispatches (the
build-lane path already documents this), and run the between-units sentry checkpoint even when the
units are producer subagents rather than builds.

### Housekeeping the drain surfaced (operator-side, not faff logic)

- PRDR-0001 was authored, admitted, and Accepted, but sits unmerged on branch
  `prdr/0001-persistent-url-shortener-mvp`; git-only has no forge PR to land it and `merge-gate
  --local` expects a build gate a doc-only branch cannot satisfy, so coverage reads 0/5 on `main`.
- Install is not clean: 31 faff skills are missing from `~/.agents/skills` (autonomous mode never
  mutates `~/.claude`, so it surfaced rather than fixed it). Run `faff sync` from the main checkout.
- The run-close bundle did not publish: `anchor-run` mints the run anchor under `<rid>/` but `bundle
  publish` looks for a `<rid>/run-close` boundary (a naming mismatch).

## Environment note

On the first drain the cage session model was `claude-sonnet-5`, not Opus as `RUN-L4.md` assumes
("every stage runs on the session model, Opus in the cage"); the second drain (2026-08-18) did run on
`claude-opus-4-8`. Findings 1 and 2 both turn on judgement calls the drain made
under load (ending the turn to "wait"; fanning four lenses at once at a rate-limited backend), so the
model actually in the cage is worth pinning before drawing conclusions about autonomous posture. The
1M context window was nowhere near full at the stop, so context exhaustion was not a factor.
