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

## P1 — A dead headless-resume claim blocks the next resume for the full heartbeat-staleness window (~2h)

Surfaced on the epoch-4 resume attempt of `run-20260819-142731-lights-out`. A `claude-box -p '... faff
lights-out --resume ...'` claimed the owner (stamped `owner.status: running`, a fresh `last_heartbeat`,
and a `run-resume` event at 14:56:10) and then **ended its turn without doing any work** — the headless
`-p` turn-ending pattern (Finding 1). The events log shows the `run-resume` event and then **35 minutes
of total silence**: no spec-review files, no further events, no heartbeat ticks. There was no live
driver. Yet the next `--resume` **refused** with *"the run's owner is running with a fresh heartbeat — a
second driver would race it"*, because the frozen 14:56 heartbeat had not yet aged past the
`sentry.stall_window_secs` (7200s / ~2h) staleness window.

So a resume that did nothing leaves the run un-resumable for up to two hours. This is the compound
consequence of two open findings: Finding 1 leaves a claimed-but-unworked `running` owner, and Finding
7 (long producers do not tick the parent heartbeat) forces the staleness window to be long, so the
reclaim window is the **only** recovery path and it is forced to ~2h. Recovered here by hand-editing the
ledger: `owner.status: running -> aborted-resumable` (which `resume.js` `classifyReEnterable` treats as
re-enterable regardless of heartbeat).

Fix (best-first): (1) never leave a claimed-but-unworked owner — stamp the owner back to
`aborted-resumable`/`escalated` on a no-work turn-exit (a `finally`/trap), or wrap the drain in a real
resume loop instead of a single `-p` shot (the Finding-1 root fix); (2) probe real process/container
liveness (the owner record carries `pid`) instead of trusting heartbeat age alone, and reclaim a dead
owner immediately; (3) treat "only event since `run-resume` is the resume itself" as a provably-dead
claim and reclaim fast; (4) fix Finding 7 so the staleness window can safely shrink to minutes.

Ref: `resume.js` `classifyReEnterable` (:53-63, refuse reason; :225-235 held/dead tests); Finding 1
(turn-ending), Finding 7 (producer heartbeat); this run's `run-ledger.json` owner block + `events.jsonl`
(`run-resume` at 14:56:10, silent thereafter).

## P1 — Per-backend `first_byte_timeout` (FAFF-885) is silently dropped on the `refs:` config form

The FAFF-885 per-backend first-byte (TTFT) override is honoured by `review-call.mjs`'s mapper
(`resolveFirstByteMs(b.first_byte_timeout ...)`) and is listed in `adversarial-backends.js`
`BACKEND_KEYS`, but the **`refs:`** resolution path strips it. `refs:` resolves through
`backends.js` `mergeBackendsNamespace -> normalizeBackend`, and `normalizeBackend` rebuilds each backend
from a **fixed field allowlist** (provider, model, host, api_key_env, seat_token_env, reasoning_off,
reasoning_effort, timeout, auth, egress) that has **no `first_byte_timeout`**. So a backend referenced by
name loses the key before it reaches the reviewer; `faff adversarial-backends --consumer spec_review`
emits the backend without it, and the reviewer falls back to the 60s default. For a local backend whose
cold prompt-eval alone is ~234s (studio qwen on a ~15K-token review prompt), that guarantees a first-byte
breach on every fresh spec — the override that exists to prevent exactly this is unreachable via the
common config form. It survives only the legacy `primary + fallbacks` and inline `adversarial.backends:`
array forms (both use `pickBackendKeys` directly, bypassing `normalizeBackend`).

Fix: add `first_byte_timeout` to `normalizeBackend`'s allowlist (backends.js), so the key rides through
the `refs:` namespace the same as `timeout` does. Verified: identical config emits with the key on the
inline `backends:` form and without it on the `refs:` form.

Ref: `backends.js` `normalizeBackend` (field allowlist), `mergeBackendsNamespace`, `resolveBackendRefs`;
`adversarial-backends.js` `BACKEND_KEYS` / `pickBackendKeys`; `review-call.mjs` `resolveFirstByteMs` (:1289).

## P2 — `reasoning_off` is inert against an OpenAI-compatible MLX server (wrong template kwarg)

`review-call.mjs`'s openai transport implements `reasoning_off` by sending
`chat_template_kwargs:{thinking:false}`. Qwen3-family / MLX chat templates gate the think phase on
**`enable_thinking`**, not `thinking`, so an `mlx_lm`-style OpenAI server ignores the kwarg and keeps
reasoning **on**. Observed against the studio `:8001` server: with `reasoning_off: true` set, North-Mini
still ran ~3.8 min and returned **empty** visible content (all output in the dropped reasoning block,
exit 11), and Qwen3.8-27B returned **non-findings-shaped** output (reasoning bled into the answer, exit
10) — so the mandatory QA lens still could not obtain a founded verdict. The ollama transport is
unaffected because it sends ollama's own `think:false`, which that server honours (see working config
below).

Fix / investigate: send `chat_template_kwargs:{enable_thinking:false}` (or both keys) for the openai
family when `reasoning_off` is set, or document that OpenAI-compatible reasoning-model servers must be
started with thinking disabled. Narrow because it only bites reasoning models behind an OpenAI-compat
local server; hosted non-reasoning models and the ollama path are fine.

Ref: `review-call.mjs` `buildOpenAiPayload` (`reasoningOff -> chat_template_kwargs:{thinking:false}`);
this session's `:8001` probes (North-Mini exit 11 empty, Qwen3.8 exit 10 malformed, both with
`reasoning_off: true`).

## Working reviewer config (proven this session)

After the three findings above, the studio local reviewer that clears the mandatory QA lens end to end
through the real `review-call.mjs` is the **ollama `:11434`** endpoint (not the OpenAI `:8001` one),
because ollama hard-codes `think:false` (honoured by that server) and the inline `backends:` form carries
`first_byte_timeout`:

```yaml
adversarial:
  timeout: 1200
  backends:                       # inline form — NOT refs: (refs drops first_byte_timeout, P1 above)
    - provider: ollama
      model: qwen3.8:27b-mlx
      host: http://studio.longhair-escalator.ts.net:11434   # ollama (no /v1, no key)
      first_byte_timeout: 1200    # cold prompt-eval ~234s; default 60s would fail it over
```

Result: `review-call.mjs` QA lens on the parked mint spec (`gk-20260819-weudrt`) returned **exit 0** with
a clean, parseable, calibrated verdict from `ollama/qwen3.8:27b-mlx` (2 major + 2 minor + 1 observation,
findings-shaped) in **~303s** cold. The single GPU serialises the fan-out, so a full 4-lens round is
~20 min wall-clock; `first_byte_timeout: 1200` covers the queued lenses (worst queued first byte ~870s).
The OpenAI `:8001` path is a dead end for reasoning models until the P2 kwarg fix lands or the server is
started with thinking disabled.

Ref: REVIEW-BACKEND-EVAL.md; this session's `review-call.mjs` runs (`:11434` ollama exit 0 vs `:8001`
openai exit 4/10/11).
