# faff issues to raise — from the P1 link-shortener L4 drains

Tool-side findings surfaced by the L4 lights-out drains against this SUT (see `P1-RUN-FINDINGS.md`
for full context and `REVIEW-BACKEND-EVAL.md` for the reviewer benchmarks). Environment/config issues
that were the operator's to fix (commit signing, ollama host scheme) are excluded — these are faff
tool changes.

---

## P0 — `FAFF_INTEGRITY_BOUNDARY` is advisory at mint but fail-closed at merge, so a runbook-correct L4 run builds but cannot ship

Surfaced by the fourth drain (resume of `run-20260819-142731-lights-out`), which is the first to reach
a build. The root epic passed every substantive L4 gate — CI green (`gofmt`/`go vet`/`go test`),
adversarial code review **pass**, code-blind holdout **meets-spec 7/7** over the real env -> transport
-> evaluate chain — and then **could not merge**. `faff merge-gate --local --level L4` refused on the
**FAFF-325 corrective-integrity leg**: the cage has no pid-1 `FAFF_INTEGRITY_BOUNDARY` declaration and
`/proc/1/environ` is unreadable (permission).

The inconsistency is the bug, not the missing boundary:
- The **mint / `--check` path** treats an unset `FAFF_INTEGRITY_BOUNDARY` as an **advisory degrade**
  (FAFF-525), proceeding on the FAFF-518 digest-custody floor (unconditional per L4 run, FAFF-520
  obligation 5). `RUN-L4.md` documents this and explicitly says *"do not fabricate one."*
- The **merge-gate FAFF-325 leg** does **not** accept the digest-custody floor as an alternative
  basis — it is **fail-closed**.

So a run minted *exactly per the runbook* arms 8/8, plans, preps, passes spec-review, builds, passes
review and holdout — then hits a wall it could never have satisfied, and the operator only discovers
this **after** an 85-minute, $35 build. Because the epic chain is linear, this single gate also blocks
the remaining four epics: the whole product is unshippable on the documented configuration.

Fix (align the two gates): either the merge-gate FAFF-325 leg accepts the same digest-custody floor
the mint path proceeds on (advisory-consistent), OR the mint / `--check` preflight fail-closes on the
identical condition so the operator learns at mint time (before spending a build) rather than at merge.
A gate that hard-blocks at merge must be a hard-block (or at minimum a loud, named hard-block-preview)
at preflight — silently letting a structurally-unmergeable run build to completion is the core defect.
Operator-side remedy in the meantime (from the drain's own note): re-launch the cage with the
corrective-integrity dirs read-only-mounted and `FAFF_INTEGRITY_BOUNDARY` declared in pid-1 (FAFF-517),
then re-invoke graft — the branch resumes straight at the merge gate (build/review/holdout all cached).

Ref: P1-RUN-FINDINGS (fourth drain), `run-20260819-142731-lights-out` graft.md + park.md; branch
`gk-20260819-wng8an-arch-compose-skeleton` (6 commits, ready to merge).

## P0 — Spec-review injects the entire faff `SKILL.md` as reviewer context

`faffter-dark-spec-review/SKILL.md` (line 84) passes `--context plugin/skills/faff/SKILL.md` to every
lens, every round. That file is 261,739 bytes — 86% of the ~76K-token review prompt — and is faff's
own gateway manual, irrelevant to reviewing a product spec.

Reproduced effects:
- Local reviewers time out ingesting it: qwen 27B hit 900s with zero output, streaming *and*
  non-streaming.
- Small-context models silently truncate and emit the WRONG contract: qwen3-coder-next truncated the
  prompt to its 16K window and returned a `faff-contract:prdr-yagni` "admit" instead of an
  architectural refutation.
- Even on completion the reviewer objects to faff's own machinery: north-mini's top "critical" refuted
  faff's first-run / gateway-load onboarding semantics (text from the injected `SKILL.md`), not the
  spec under review.

Proven fix: drop that `--context`. The prompt falls from ~67K to ~8.3K tokens; qwen 27B goes from a
900s timeout to a clean 137s completion with an on-point verdict; per-call cost drops ~9×. Apply the
same removal in `faffter-dark-adversarial-review`. A lens should receive only `--diff <spec>`,
`--context <the files the spec names>`, and its `--system <lens brief>`.

Ref: P1-RUN-FINDINGS Finding 10.

## P0 — The drain ends its `-p` turn expecting a background resume headless mode never delivers

On a mandatory review re-run the drain launched the step in the background and ended its turn ("the
spec-review re-run is now underway in the background ... I'll pick up when it completes"). Headless
`-p` has no scheduler, so ending the turn exits the cage and nothing resumes. This is the direct cause
of two non-completions: run 1 ended the turn to "wait out" a 429; run 3 ended it on a backgrounded
review. Both left the run parked with no build.

Fix: the drain must never end a turn with an in-turn step still pending (back off and retry in-turn,
or take the held-at-review disposition and continue the queue), and/or the launcher must wrap the
drain in an explicit resume loop (`faff lights-out --resume <id>` + re-fire until `owner.status:done`)
rather than a single `-p` shot.

Ref: P1-RUN-FINDINGS Finding 1 (recurred across drains 1 and 3).

## P1 — `review-call.mjs` streaming idle-hangs against a buffering backend

`review-call.mjs` sends `stream:true`. A server that buffers the whole response rather than flushing
incrementally (the studio MLX ollama server) emits no bytes until done, so review-call's idle-timeout
fires at the full `--timeout` (900s). A stream timeout is classified transient and retried, so
worst-case per-backend wall-clock is ~6× the timeout (~90 min) before failover. A reachable-but-
buffering primary is therefore worse than an unreachable one, which fails over instantly, and it makes
any studio ollama backend unusable in the fallback chain.

Fix: a first-byte (time-to-first-token) deadline distinct from the overall timeout, and/or a
non-streaming request mode, and/or detect a non-streaming server and fail over fast rather than
idle-waiting the whole window.

Ref: P1-RUN-FINDINGS Finding 10 (diagnosis), REVIEW-BACKEND-EVAL.md (all probes had to be run
non-streaming to get any output).

## P1 — Spec-review convergence depends on reviewer stability the fallback chain can violate

The prep<->review loop grants another round via the convergence signal (strictly-decreasing objection
count, blocker-free latest, no new lens objecting — `spec-review-convergence.js`). All three signals
assume the SAME reviewer judges every round. But the adversarial slot re-runs `faff
adversarial-backends` per round and nothing pins the round-1 *serving* backend, so a flapping primary
(429 or timeout on a later round) silently drifts the serving reviewer. A different model raises its
own fresh objections → the detector reads churn / a count increase → forces the loop-cap park. Swapping
reviewers mid-loop almost guarantees the gate never clears.

Fix: pin the round-1 serving backend for the duration of a spec's review loop (the slot already
records "backends-served", so the hook exists), or otherwise guarantee reviewer identity across the
rounds of one spec.

Ref: P1-RUN-FINDINGS Finding 11.

## P1 — The detached sentry poller ignores `FAFF_RUN_HEARTBEAT_STALE_SECS`; long producer subagents don't tick the parent heartbeat

Two halves of one false-positive abort:
1. The env override `FAFF_RUN_HEARTBEAT_STALE_SECS` is honoured only by the cooperative `faff sentry
   check` (`sentrycheck.js`); the detached poller reads its window from the config key
   `sentry.stall_window_secs` (`sentry.js`, default 900). So forwarding the env var into the cage does
   nothing for the poller — the third drain's abort record shows `stall_window_secs: 900` despite the
   env var being set to 7200.
2. A long foreground plot/prep producer subagent (~16 min) never ticks the parent `run_dir` heartbeat
   — the build lane ticks its own, but producer coverage is explicitly deferred — so the parent
   heartbeat ages past the window and the poller marks the ledger `aborted-resumable` while the run is
   healthy and progressing.

Harmless so far only because the abort is `reconcile-only` when no `FAFF_INTEGRITY_BOUNDARY` is
declared; once one is declared the abort becomes trusted and could halt a healthy run.

Fix: make the detached poller honour the same env knob (or clearly document that `sentry.stall_window_secs`
is the poller's lever), and tick the parent heartbeat from inside long producer subagents.

Ref: P1-RUN-FINDINGS Finding 7 (with the poller correction).

## P2 — No guard against a reviewer that can only ever reject

A reviewer that returns mono-severity — north-mini stamped 4/4 lenses `critical` on a spec a
calibrated model (qwen 27B) rated major/major/minor/critical — forces `reject-approach` every round
under `aggregate.mjs`'s roll-up, which parks the run at the loop cap regardless of spec quality.
Neither the aggregator nor the loop-cap detects a reviewer that is incapable of passing. Worth
considering a calibration/liveness check on the reviewer (e.g. flag a backend that never returns a
non-blocking verdict), or documenting a reviewer-selection bar.

Ref: REVIEW-BACKEND-EVAL.md (north-mini vs qwen calibration).

## P2 — Scenario-holdout is optional and may be unpopulated in autonomous runs, degrading the holdout to code-blind testing

faff's holdout has two independent axes: **code-blind** (the code is withheld from the evaluator —
`code_blind: true`, structurally enforced) and **scenario-holdout** (individual criteria marked
`holdout: true` are withheld from the *builder* so it cannot build-to-the-test — the ML sense). The
second axis is real and fully wired: both spec producers instruct it (`faffter-noon-spec` line 71,
`faffter-dark-nlspec` line 151 — mark a minority, ~1/3, never all), and `admissibility.js` (FAFF-275)
parses the markers, tracks `holdout_counts`, and emits an over-withholding advisory.

But marking is **optional and LLM-discretionary** ("zero holdouts is fully valid"). In the fourth
drain's built epic (`gk-20260819-wng8an`, produced by `faffter-dark-nlspec`) there is no evidence any
criterion was withheld — so that holdout reduced to **code-blind acceptance testing of the fully
visible DoD**, which stops the *evaluator* gaming the pass but not the *builder* building-to-the-test.
If autonomous producers habitually default to zero holdouts under load, most faff "holdouts" are only
code-blind, and the stronger anti-overfit guarantee the mechanism exists to provide is never actually
in force.

Fix / investigate: measure how often autonomous `faffter-noon-spec` / `faffter-dark-nlspec` actually
populate `holdout: true` across real specs; if it is rarely or never, either make a minimal holdout
non-optional for born-verifiable specs that can support one (the producers already guard against
over-withholding), or surface `holdout_counts == 0` as an advisory on the holdout verdict so an
operator can see when a "holdout" was really just code-blind testing.

Ref: HOLDOUT-PROOF.md (two-axes section); `faffter-noon-evaluate/SKILL.md` line 24
(`holdout: true` criteria).
