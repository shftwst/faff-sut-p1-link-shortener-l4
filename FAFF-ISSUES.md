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

## P0: A dead resume-claim turn is not released because this run's settings.json is missing the two Stop hooks built for it

Original framing (kept for the record): the drain ends its `-p` turn expecting a background resume
that headless mode never delivers. That reads as an open design hole in the drain. It is not. The
guard hooks exist in current faff; this run's hook wiring is short two of them.

What actually happens. A headless `claude -p '... faff lights-out --resume ...'` claims the run owner
(stamps `owner.status:running`, a fresh `last_heartbeat`, and a `run-resume` event) and can then end
its turn having done no work. The frozen-fresh heartbeat then makes the next `--resume` refuse to
re-enter for up to the whole staleness window, because `runIsHeld` is heartbeat-only (FAFF-233). So the
harm is not "nothing resumes forever"; it is "the claim is stuck held, and re-fire is blocked until the
window ages out". This is the churn my earlier reconcile-and-refire reflex kept fighting by hand.

Current faff has six Stop hooks (`hooks-ensure.js:36`, `FAFF_STOP_HOOKS = ["runcheck", "prepcheck",
"inflightcheck", "resumecheck", "sentrycheck", "turncheck"]`). Two bear on this failure:

- `resumecheck` (FAFF-896, `lib/resumecheck.js`): the purpose-built write-side fix. It does NOT block,
  because a `block` payload cannot keep a terminating `-p` alive and would just leave the owner as a
  `running` corpse. Instead, at turn-end, if the tail event in the append-only log is still that same
  `run-resume` (proof the claim did zero work), it stamps the owner back down to `aborted-resumable`
  under the FAFF-527 epoch/session lock. That releases the claim so the very next `--resume` re-enters
  at once, rather than waiting out the staleness window. It never age-gates this same-session release
  (the failure fires seconds after the claim). A read-side backstop (`resumeProvablyDead` feeding
  `classifyReEnterable` in `lights-out.js`) covers the hard-kill case where no Stop event ever fires.
- `turncheck` (FAFF-854, `lib/turncheck.js`): the broader state-based companion. It reads
  `owner.status` and catches a non-terminal turn-end while the status is still `running`, whatever the
  trigger.

- `inflightcheck` (FAFF-884, `lib/inflightcheck.js`), which this run does wire, is not the relevant
  guard here: it blocks Stop only when an owned fresh marker is open (written by `--open` just before a
  producer dispatch), so it covers first-dispatch onward, never the resume-claim to first-dispatch
  window.

This run's `.claude/settings.json` (dated Aug 20) wires four Stop hooks: `runcheck`, `prepcheck`,
`sentrycheck`, `inflightcheck`. It wires neither `resumecheck` (FAFF-896) nor `turncheck` (FAFF-854),
both of which post-date the file.

Empirical fit. In run-20260819-142731-lights-out: epoch 14 ended ~3 min after its resume claim, in the
unguarded window with no `resumecheck` to release the stuck claim and no `turncheck` to catch
`owner.status:running`. Epoch 15 reached the inflightcheck-guarded fan-out and ran ~43 min to a clean
park (`owner.status:done`, `stop_reason: product-incomplete`).

Fix: run `faff hooks-ensure` in the SUT (idempotent add/normalize; supports `--dry-run --json`).
Verified by dry-run 2026-08-28: it adds `resumecheck` and `turncheck` and leaves the four existing
Stop hooks and the three PreToolUse fences untouched. No drain-code change is needed for this run; the
mechanism was two missing hooks, not a missing resume loop.

Ref: P1-RUN-FINDINGS Finding 1 (re-diagnosed epoch-15). hooks-ensure.js:36; lib/resumecheck.js
(FAFF-896); lib/turncheck.js (FAFF-854); lib/inflightcheck.js (FAFF-884).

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

Update (2026-08-28, run-20260819 epoch-15): item 2 did not recur. The parent heartbeat stayed live
through the epoch-15 spec-review fan-out (last tick 06:32, run-end 06:35), so the producer honoured its
own milestone-tick contract (`producer_tick_max_secs`, default 600s) during the fan-out. Note this is a
prose contract the producer keeps, not a Node guarantee: supervisor auto-tick (FAFF-877) still does not
wrap Agent-tool fan-outs. The sentry-poller never ticks the heartbeat under any circumstance; it is
read-only and can only abort. Item 1 (the poller reading `sentry.stall_window_secs`, not the env knob)
is unverified against current faff and may still hold.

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

## RESOLVED (was P1) — Per-backend `first_byte_timeout` was silently dropped on the `refs:` config form

**RESOLVED this session** — `normalizeBackend` now carries `first_byte_timeout`, verified: `faff
adversarial-backends --consumer spec_review` emits both refs-resolved backends with `first_byte_timeout:
1200` intact. Original report below.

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

## PARTIALLY RESOLVED (was P2) — `reasoning_off` on the openai path is now correct but model-dependent; north-mini-code ignores it

**FAFF-898 fixed the transport**: `buildOpenAiPayload` now sends `chat_template_kwargs:{thinking:false,
enable_thinking:false}` (both keys) when `reasoning_off` is set — `enable_thinking` is the key Qwen3 /
vLLM / SGLang / HF / MLX chat templates actually read. Verified head-to-head against `:8001/v1`:

- **Qwen3.8-27B-4bit — WORKS.** With `reasoning_off:true` it goes straight to findings; the QA lens
  returned a clean, parseable, calibrated verdict (critical/major/major/minor/observation), exit 0. The
  earlier empty/malformed output is gone.
- **North-Mini-Code-1.0-6bit — STILL BROKEN.** It **ignores** `enable_thinking:false` and keeps
  reasoning. A raw `/v1/chat/completions` probe confirmed: on a tiny prompt it returns
  `content:"### minor: …"` **and** a 326-char `reasoning_content` (thinking present despite the kwarg);
  on a real (large) review prompt its unbounded reasoning consumes the entire `num_predict` (2000) budget
  before it emits any findings, so `content` is empty → **exit 11 (NO_FINDINGS_CONTENT)**. It works only
  on trivial prompts and cannot serve as a reviewer at `:8001` for real specs.

So `reasoning_off` is correct at the transport layer, but its *effect* is model-dependent: a template that
honours `enable_thinking` (qwen) works; one that ignores it and reasons unboundedly (north-mini-code)
still yields empty content on real prompts.

**Why north-mini specifically (Cohere root cause).** North-Mini-Code is a **Cohere "North"** reasoning
model. Cohere's reasoning control is **native and different**: `thinking: {"type": "disabled"}` (default
`"enabled"`), with reasoning unlimited by default (optional `thinking: {"token_budget": N}`) and split into
`type:"thinking"` vs `type:"text"` blocks (https://docs.cohere.com/v2/docs/reasoning). faff's `enable_thinking`
is a Qwen kwarg, so it is a no-op for a Cohere model — and the *unlimited default* is exactly why its
reasoning exhausts `num_predict`. **Tested against the `:8001` MLX server: none of the disable forms work** —
`enable_thinking:false`, top-level `thinking:{type:"disabled"}`, and `chat_template_kwargs:{thinking:{type:"disabled"}}`
all still return a non-empty `reasoning_content` (raw probe: ~305-313 bytes each, identical to baseline). So
the MLX server maps no request param to the North template's thinking gate; north-mini's reasoning cannot be
disabled at `:8001` by any param, making it unusable there for real (large) prompts regardless. The
Cohere-native `thinking:{type:"disabled"}` is honoured only by Cohere's own API (e.g. openrouter
`cohere/north-mini-code`), which faff's openai adaptor does not send.

Remaining fix / investigate: (a) `review-call.mjs`'s exit-11 "empty content" should distinguish an
answer-in-`content` model that ran out of budget on reasoning — **empty `content` + large
`reasoning_content` + `finish_reason:length`** — from a genuine empty/refusal; that case is
budget-exhaustion, so raise `num_predict` and retry (or surface "reasoning exhausted budget") rather than
a bare NO_FINDINGS_CONTENT. `accumulateSse` reads only `choices[].delta.content`/`message.content`, never
`reasoning_content` (correct — the answer is not in reasoning; the point is the diagnostic). (b) a
reviewer-selection note: a reasoning model that ignores thinking-disable is unusable as an L4 reviewer on
large prompts.

Ref: `review-call.mjs` `buildOpenAiPayload` (FAFF-898: thinking:false + enable_thinking:false),
`accumulateSse`; this session's `:8001/v1` probes (qwen exit 0 parseable; north-mini exit 11 empty; raw
probe: non-empty `content` on a tiny prompt + 326-char `reasoning_content` despite `enable_thinking:false`).

## Working reviewer config (validated this session)

**qwen is the validated reviewer on either path; north-mini-code is not a usable fallback at `:8001`
(reasoning-budget exhaustion, above).** Two working paths through the real `review-call.mjs`:

**ollama `:11434`** — simplest (no `/v1`, no key; ollama hard-codes `think:false`, honoured):
```yaml
adversarial:
  timeout: 1200
  backends:                     # inline OR refs: — first_byte_timeout now rides both (RESOLVED above)
    - provider: ollama
      model: qwen3.8:27b-mlx
      host: http://studio.longhair-escalator.ts.net:11434
      first_byte_timeout: 1200
```

**openai `:8001/v1`** — now works for qwen after the fixes (needs `/v1`, `api_key_env`, **bare** model
ids like `Qwen3.8-27B-4bit`, and `reasoning_off:true`):
```yaml
  studio-qwen:
      provider: openai
      model: Qwen3.8-27B-4bit
      host: http://studio.longhair-escalator.ts.net:8001/v1
      api_key_env: OMLX_API_KEY
      reasoning_off: true
      first_byte_timeout: 1200
```

Both return clean, parseable, calibrated qwen verdicts (exit 0). The single GPU serialises the fan-out, so
a full 4-lens round is ~18-20 min; `first_byte_timeout: 1200` covers the queued lenses (worst queued first
byte ~870s).

Ref: REVIEW-BACKEND-EVAL.md; this session's `review-call.mjs` runs (ollama `:11434` and openai `:8001/v1`
both exit 0 for qwen; north-mini exit 11 empty at `:8001/v1`).

## P1 — L4 resume misclassifies a git-only merged epic as `claimed-shipped-unmerged`

Surfaced on the epoch-6 resume of `run-20260819-142731-lights-out`. The re-entry plan flagged the
root skeleton `gk-20260819-wng8an` as `park (divergent, needs-human): [claimed-shipped-unmerged]`, but the
epic genuinely merged in epoch 2 — `merge-record.json` = `{pr:0, head_sha:2e1647b…, merged:true,
integrity:custody-trusted}`, and `git branch --contains 2e1647b` → `* main` (git-only, no remote).

Root cause: `resume.js` `resolveDivergence` (lines 119-122) reconciles a shipped epic ONLY when the
resume-store entry carries `recorded`/`observed`; otherwise it falls through to
`{class:"claimed-shipped-unmerged", detail:"shipped claim with no merge evidence available at resume"}`.
The L4 resume path never assembles that evidence — it does NOT read `merge-record.json` or do the git-only
`git merge-base --is-ancestor <head_sha> <base>` ancestry check that the run-end reconcile (beep-boop step
11.5, git-only branch) does. So the two reconcile call-sites are inconsistent, and every resumed
prior-shipped epic is falsely flagged divergent needs-human — worse in git-only, where the evidence is
trivially local. `drain_remainder:true` means it doesn't halt the run, but it mints a false needs-human
and can mislead the operator that the merge didn't happen.

Fix: the resume plan should assemble `recorded`/`observed` for each shipped epic exactly as step 11.5 does
(read `merge-record.json` as `recorded`; for `pr==0` set `observed.pr_merged := git merge-base
--is-ancestor <recorded.head_sha> <base>`), then call `reconcileShipped` — so a genuine merge classifies
`consistent`/skip, not the no-evidence fallback.

Ref: `resume.js` `resolveDivergence` (:119-122); `reconcile.js` `reconcileShipped`; beep-boop step 11.5
git-only signal assembly (the call-site that DOES gather evidence); this run's
`gk-20260819-wng8an/merge-record.json` + git ground truth.

## P1 — Severity-heading format variance can silently drop findings and flip the verdict

In the epoch-6 spec-review the infosec lens emitted **bracketed** severity headings (`### [major]:`,
`### [minor]:`) while the other lenses emitted **bare** (`### minor:`). `review-call.mjs`'s
`SEVERITY_HEADING_RE` tolerates the optional bracket (`\[?`), so it parsed correctly here — but any
stricter or bare-only consumer of a lens's findings would fail to recognise the infosec findings, score
infosec `clear`, drop its **major** DoS objection, and flip the aggregate from `reject-approach`
(refuted 3/4, majority) to `revise` (refuted 2/4, below majority). So verdict correctness depends on every
lens model formatting severity headings identically — a real decorrelation-parser risk across a
multi-model panel. (Related calibration wobble, informational: the infosec refuter's prose called the DoS
"a critical availability risk" but tagged the finding `[major]`; `aggregate.mjs` keys off the tag, so no
`critical` veto fired.)

Fix: normalise severity headings to one canonical form before aggregation (strip/accept brackets
uniformly), or assert a single canonical heading grammar and fail loud on a non-conforming lens rather
than silently scoring it clear.

Ref: `review-call.mjs` `SEVERITY_HEADING_RE` / `splitFindings`; `aggregate.mjs` majority roll-up; epoch-6
`fanout-result-e6.json` + `verdict-block-e6.txt` (infosec `### [major]:` vs others' bare headings).

## P2 — `faff merge-fence` PreToolUse hook false-positives on read-only git

A pure read — `git merge-base --is-ancestor <sha> main` (plus `git ls-files`, `git log`) in one shell
call — was blocked by the `faff merge-fence --hook` guard with *"raw base-branch mutation is not the
sanctioned merge path on a no-remote repo"*. `merge-base --is-ancestor` mutates nothing; the matcher keys
on `main` + git without checking the subcommand is read-only, so it blocks legitimate base-branch
introspection, not just mutations.

Fix: the merge-fence matcher should gate only on mutating git verbs (checkout/merge/reset/rebase/push/
branch-force/update-ref), and exclude read-only subcommands (`merge-base`, `log`, `rev-list`,
`branch --contains`, `ls-files`, `show`, `cat-file`, `diff`, `status`).

Ref: `faff merge-fence --hook`; blocked a read-only introspection command this session.

## P2 — QA lens request references `refute-QA.md` (uppercase) but the file is `refute-qa.md`

The QA `LensRequest.argv` passes `--system …/refute-QA.md` (uppercase `QA`) while the bundled brief is
`refute-qa.md` (lowercase). It resolves on a case-insensitive filesystem (this box) but would fail with
file-not-found on a case-sensitive one, breaking the QA lens entirely. Observed both in the parked run's
captured argv and live this session.

Fix: make the request path match the on-disk filename (lowercase), or normalise casing at resolution.

Ref: `faffter-dark-spec-review` QA LensRequest argv (`refute-QA.md`) vs bundled `refute-qa.md`.

## P2 — No mechanism to ratify a documented-accepted tradeoff past the adversarial spec-review gate

The epoch-6 spec-review returned a founded `reject-approach` whose load-bearing objection (infosec major:
unauthenticated/unrate-limited `POST /shorten` → storage-exhaustion DoS) attacks a tradeoff the mint spec
**explicitly documents as deliberately accepted**. The adversarial reviewer is prompted to refute, so it
(correctly) flags the known risk; `aggregate.mjs` has no signal for "the author considered and accepted
this," so a majority-flagged documented tradeoff can **never** clear the gate — it always
`reject-approach`es and (via the cap-2 re-spec loop) escalates needs-human. A born-verifiable spec that
deliberately carries a bounded risk is therefore unpassable by the L4 adversarial gate without a human
scope decision. Arguably correct (a human should ratify a DoS acceptance), but there is no
ratification path, so the "lights-out" flow cannot autonomously ship such a spec even when the tradeoff is
intended.

Fix / investigate: a spec-author ratification signal the reviewer/aggregator honours for an
explicitly-documented accepted risk (e.g. a `**Accepted-risk:**` marker that downgrades a matching
objection to observation, audited), or document that a deliberate-tradeoff spec is expected to escalate
needs-human by design.

Ref: epoch-6 `verdict-block-e6.txt` (`reject-approach`, infosec major = documented-accepted tradeoff);
`aggregate.mjs` majority/severity roll-up (no author-acceptance input).

## Note — reinforces P1 reviewer-stability (Finding 11): spec verdicts are not backend-invariant

The epoch-2 park record predicted "a completed QA lens should approve and promote," based on epoch-2's
convergence (objections 13→7→2) produced by the **nvidia glm-5.2 + gemini** chain. Against the now-configured
local `qwen3.8:27b-mlx`, three of four lenses refute → `reject-approach`. The convergence was
backend-specific, not a property of the spec — a swapped reviewer changes the verdict, reinforcing the
convergence-depends-on-reviewer-stability finding above. A spec's pass/fail is not invariant across the
backend chain, so a mid-loop reviewer swap (or a between-epoch config change) can legitimately overturn a
prior "converging" trajectory.

Ref: P1 spec-review-convergence / reviewer-stability finding above; epoch-2 vs epoch-6 verdicts on the
same unchanged mint spec.

## P1 — L4 guardrail preflight uses each subcommand's own unit tests (`--selftest`) as the "reachability" gate, so a correctly-configured run is refused while the operator learns nothing about their setup

Surfaced on the epoch-9 resume of `run-20260819-142731-lights-out`. `faff lights-out --resume … --check`
refused with `guardrail:budget: budget not live (absent) — its CLI contract failed the launch
reachability probe; fail-closed, no reduced mode`, while the budget config was valid and healthy:
`budget.tokens: 300000000` set, `faff budget check` exit 0 and not breached (73.5M/300M tokens, ~$71.34),
`faff budget --selftest` exit 0. On a plain retry moments later the same preflight returned
`proceed:true, state:aborted-resumable, refusals:[]`, and the probed selftest ran in ~140ms. So a
correctly-configured, resumable run was refused by a transient probe result, not by any operator-fixable
condition.

Root cause: the per-guardrail "reachability" probe runs the guardrail subcommand's **own unit-test
suite** as the launch gate. `lights-out.js` (:800-803) loops every CLI-backed guardrail through
`probeContractReachable(binPath, g.probe)` (:536-540), which spawns `<bin> <probe> --selftest` with a
**20s timeout** and treats any non-zero exit as `absent`; `armed[id] = reach[id] ? "live" : "absent"`
(:285) and a non-live guardrail hard-refuses the whole run fail-closed (:337). This applies to **all
seven** CLI-backed guardrails, not just budget: admissibility (`admissible`), spec_review (`contract`),
terminating (`run-done`), budget (`budget`), observability (`events`), kill_switch (`sentry`), holdout
(`holdout`). Only `container` (probe:null) is exempt and checks a real condition (`container ===
"contained"`).

Why this is the wrong check for a consumer preflight:
- A unit test attests, at ship time, that the code works. Re-running it on the consumer's machine at
  launch tests the shipped library, not the one variable that is actually in question at resume time:
  the operator's own config and conditions. A passing/failing selftest tells the operator nothing they
  can act on about their setup.
- It is fail-closed on a 20s spawn timeout wrapped around a pure ~140ms suite, so transient load (here,
  the moment right after an e9 fan-out teardown) false-refuses a whole resume. A stale reviewer host or
  a busy box should never flip a correctly-configured budget to "absent."
- It hand-holds faff developers in the one place it should not: mid-development a subcommand's tests may
  legitimately be red or in flux, and dev runs are expected to break and get recorded (this drain is
  exactly that) — a per-launch unit-test gate blocks that instead of letting it proceed and surface
  findings. Test-passing is a CI/ship concern, not a consumer runtime gate.
- The stale/miscopied-binary risk this probe was reaching for already has a correct home: `faff doctor`
  runs on entry and checks for a stale copy-install (real dirs vs repo symlinks) — an install-state
  check, not a unit-test run. The selftest probe is redundant with it and, unlike it, flaky.

Fix: drop `--selftest` as the reachability signal for every guardrail. Verify **consumer-owned**
variables instead — for each guardrail, that its config is present and valid and its runtime conditions
hold, each refusal naming something the operator can fix. The correct shape already exists next to the
bad gate: `budgetCeilingSet` (spend/time ceiling set and well-formed, :816/:372) and `meteringMeasurable`
(the token meter can actually read this run's spend, :824/:437) are consumer-condition checks and should
be the model for the rest. Keep the stale-binary concern where it belongs (the `faff doctor` install
check, or a version/build handshake), not a unit-test run on every launch.

Ref: `lights-out.js` reachability loop (:800-803), `probeContractReachable` (:536-540), `armed`
computation (:285), fail-closed refusal (:337); the correctly-shaped consumer gates `budgetCeilingSet`
(:816/:372) and `meteringMeasurable` (:824/:437); `LIGHTS_OUT_GUARDRAILS` probe map (:52-59); `faff
doctor` stale copy-install check; this session's epoch-9 `--check` (budget absent, then proceed:true on
retry; `budget --selftest` exit 0 in ~140ms).

## P1 — Spec-review fan-out prompt ordering defeats the prompt cache; reorder to a shared-context prefix for ~2x on serialising local backends

**Labels:** `Phase 0` (foundational + cheap: a prompt reorder, no quality change, ~2x on the fan-out — do early)

The spec-review (and code-review) call is `messages: [{system}, {user}]` where `system` = the per-lens
refuter brief (`refute-<lens>.md`, **different** per lens) and `user` = the context files + spec/diff
(**identical** across all lenses). Because the differing lens brief is the token **prefix**, the four
lenses share no cacheable prefix even though ~95% of each prompt (the ~15K-token context+spec block) is
byte-identical. So the fan-out re-prefills that shared block once per lens — and on a single-GPU local
backend the lenses serialise, so it pays the full prefill 4x.

Measured on the studio OMLX qwen (`Qwen3.8-27B-4bit`), 4-lens fan-out, cold, concurrent:
- **Current (lens-first):** every lens `cached_tokens=0`; four full ~16.5K-token prefills stack in the
  serialised queue; **panel 1209s (~20 min)**.
- **Reordered (shared-context prefix, lens instruction trailing):** lens 1 does the full prefill and
  caches the shared prefix; lenses 2-4 report `cached_tokens=14336` (the shared block, hit); **panel 607s
  (~10 min) — ~2.0x faster**, with identical review content (the model sees the same material, just
  ordered material-then-task).

Key point: the cache helps **even though all four lenses are fired concurrently**, because the backend
serialises them — lens 1 populates the cache before 2-4 get the GPU. Concurrency of *firing* doesn't
defeat it; only concurrency of *execution* would, which this server doesn't do. The win is a pure prefill
saving (4 prefills -> 1); generation is unchanged, so it's larger on prefill-heavy/large-context backends
(the ollama `:11434` endpoint, prefill ~234s, would see a bigger relative win) and smaller where
generation dominates.

Fix: restructure the review prompt so the shared context/diff is the common prefix and the per-lens
refuter instruction trails it (e.g. context+spec as the system message, the lens brief as a short user
turn) — free ~2x on the serialised fan-out with zero quality change. Optionally warm the shared prefix
with one request before firing the rest, to guarantee the hit on any backend regardless of its
concurrency model.

Ref: measured this session with the `review-bench` kit (`AB-current-fanout` vs `AB-reordered-fanout`,
cold cache-bust, concurrent); `review-call.mjs` `buildChatPayload` / `assembleUserMessage` (system=lens,
user=context+diff).

## P2 — Both configured reviewer backends on one physical host is a single point of failure

On the epoch-8 resume the mandatory L4 spec-review chain was `[studio-qwen :11434, studio-qwen :8001/v1]`
— two endpoints on the **same physical studio machine**. When that host went offline mid-epoch, both
chain elements connect-timed-out (probe-confirmed), all four lenses returned exit 9 (mandatory-chain-
outage), and the run parked `reviewer-transport-outage` with no reachable fallback. A chain with no
independent (different-host) backend gives no decorrelation against a single machine outage; the hosted
fallbacks (gemini/nvidia) had been removed. Worth a config-lint advisory when every backend in a
mandatory L4 chain resolves to the same host, and/or documenting that an L4 reviewer chain should include
one independent-host backend.

Ref: epoch-8 park (studio host down, both `:11434` and `:8001/v1` connect-timeout).

## P2 — `review-call.mjs`'s stream-timeout message echoes the configured timeout, not the elapsed time

On the epoch-8/9 outage, chain[0] failed with `transport-failed (stream timed out after 1200000ms)` even
though the fan-out had only been running ~4 minutes — the `1200000ms` is the configured `--timeout` value
printed verbatim in the message template, not the measured elapsed. A fast failure therefore reads as a
20-minute hang, which misleads outage diagnosis. Fix: report the actual elapsed (`Date.now() - start`) in
the stream-timeout message, keeping the configured deadline as a separate labelled field.

Ref: epoch-8/9 fanout-err (chain[0] "stream timed out after 1200000ms" at ~4 min wall-clock).

## P1: Spec-review refuters get no appetite or PRD signal and there is no arbiter, so an in-scope MVP-vs-production tradeoff cannot converge and parks needs-human even at L4/full

This generalises the two narrower P2 findings above ("No mechanism to ratify a documented-accepted
tradeoff past the adversarial spec-review gate" and "No guard against a reviewer that can only ever
reject"). Epoch-15 is the clean demonstration: not a transport outage this time (studio `:8001` served
all four lenses, fan-out exit 0), a genuine founded `reject-approach` at review round 7 on the amended
mint spec `gk-20260819-weudrt`. Methodology clear; architectural, infosec, and QA each carry a major.
Owner status done, stop_reason product-incomplete, the whole linear chain (redirect, TTL, acceptance
suite) blocked behind it.

Of the five founded majors, only some are real spec defects, and none actually needs a human:

- Two object against a topology the PRD lists as a **non-goal**. The architectural major ("in-process
  `RemoteAddr` limiter is correct only for a single api instance, breaks at more than one replica") and
  infosec major #2 (`RemoteAddr` keying pools all clients behind a proxy/LB) both demand multi-instance
  or proxied deployment. The already-merged architecture-decision epic froze the opposite:
  `gk-20260819-wng8an.md:60` and `:284`, "Single-region, single-instance deployment for v1; no
  horizontal scaling, connection pooler, or read replica is required at this stage." The mint spec
  itself argues the in-process limiter is correct for the single-container stack it ships
  (`gk-20260819-weudrt.md:130`, `:343`). The refuter read that rationale and refuted it anyway.
- Three are in-place-fixable prep defects, not scope calls: infosec major #1 (limiter fails open on an
  allocation/bookkeeping error, should fail closed), QA major #1 (405 `method_not_allowed` structured
  body has no scenario and contradicts Go `ServeMux`'s plain-text 405), QA major #2 (rate-limit scenario
  is non-deterministic under window alignment and declares no reset oracle).

Root cause, with source citations from the faff tree:

1. L4 pins appetite to `full` unconditionally; the `.faffrc.yaml` `appetite` value is ignored during a
   live lights-out run (`config.js:508` `VALID_APPETITES` has no level above `full`; `config.js:529`
   returns `full` when the ledger is L4; `SKILL.md:770`). Raising the appetite is not available, the run
   is already at the ceiling.
2. The reject-approach loop is not appetite-scaled. The prep-review cap is a fixed 2 rounds at every
   appetite (`faff-prep/SKILL.md:165`; enforced in `spec-review-convergence.js`), while the post-build
   code-review loop scales `{low:1, medium:3, high:5, full:10}` (`review-iteration-cap.js:21`). So
   `full`/L4 buys five times the code-review persistence and zero extra spec-review persistence, which
   is the one gate where an MVP-vs-production disagreement lives.
3. The refuters receive no appetite, no PRD, and no MVP-grade signal. A lens call carries only
   `--system --context --diff` (`faffter-dark-spec-review/SKILL.md:88`). The architectural refuter
   penalises over-build but offers no symmetric acceptance of an appropriately-scoped under-build;
   infosec flags fail-open with no MVP carve-out (`refute-infosec.md:16`); QA flags any DONE item without
   a scenario (`refute-qa.md:11`). An MVP-appropriate simplification scores the same as a production
   correctness defect.
4. Aggregation is a pure majority/severity roll-up with no arbiter (`aggregate.mjs:80-87`;
   `faffter-dark-spec-review/SKILL.md:51`, "nothing above it ... arbiter ... is shared"). Nothing weighs
   "this objection demands a topology the PRD lists as a non-goal" or "the producer's scoping is ratified
   by a merged architecture decision."
5. The one lens that could judge scope-appropriateness is barred from doing so. Methodology is instructed
   "Do not re-derive value, scope, or risk from scratch" (`refute-methodology.md:6-7`) and judges
   increment sizing, not implementation grade. It is clear here but has no power to overrule the design
   lenses.

Consequence: a born-verifiable, PRD-consistent MVP spec whose design lenses can always find a
production-grade objection can never converge. The fixed cap-2 and churn detector then park needs-human,
which is the correct tie-breaker for a genuine producer-reviewer stalemate but the wrong outcome when the
disagreement is only implementation grade within a fixed PRD. At L4 this defeats the stated "maximum
agency, resolve everything resolvable" intent for exactly the class of decision that should be
resolvable.

Fix / investigate (any one lets this class converge without a human):

- (a) Pass the appetite level and the PRD non-goals into the refuter context, and instruct the design
  lenses to accept an explicitly-argued, PRD-consistent MVP scoping rather than refute it, symmetric to
  the over-build objection they already carry.
- (b) Add an arbiter above the majority roll-up that downgrades a design-lens major to an observation
  when it contradicts a ratified PRD non-goal or a merged architecture decision, audited.
- (c) Scale the spec-review reject cap by appetite the way the code-review loop already does, so `full`/L4
  gets more re-spec rounds to fix the genuine in-place defects and argue the scope objections down.

Update (2026-08-29): part of this is now built. The spec-review judge (FAFF-922, `faff contract
spec-judge-verdict`) is exactly fix option (b) above: a higher-authority arbiter that weighs the
standing objections and rules ship/escalate/keep-going before a live loop parks
(`faff-prep/SKILL.md:194`). So root-cause point 4 ("no arbiter") is no longer wholly true. Two things
keep it from resolving this specific park, both recorded in the P2 below ("The spec-review judge only
intercepts a live would-be-park"): the judge's accept-bar bars it from accepting over a standing
infosec major (`faff-prep/SKILL.md:200`), and it fires only inside a live loop, never on an
already-recorded park. Fixes (a) feed appetite + PRD non-goals to the refuters and (c) appetite-scale
the reject cap are still unbuilt and still the right direction for making this class converge upstream
of the judge.

Ref: `run-20260819-142731-lights-out` epoch-15 `gk-20260819-weudrt/park-record.json`
(founded-reject-approach, round 7, five majors, methodology clear); `gk-20260819-wng8an.md:60`, `:284`
(ratified single-instance non-goal, merged at `2e1647b`); `gk-20260819-weudrt.md:130`, `:343`
(in-process limiter rationale); faff source `config.js:508`, `:529`, `SKILL.md:770`, `:763`, `:712`,
`faff-prep/SKILL.md:146`, `:165-167`, `review-iteration-cap.js:21`, `faffter-dark-spec-review/SKILL.md:88`,
`:51`, `aggregate.mjs:80-87`, `refute-architectural.md`, `refute-infosec.md:16`, `refute-qa.md:11`,
`refute-methodology.md:6-7`.

## P2: The spec-review judge only intercepts a live would-be-park, so an already-parked review deadlock is never re-judged on resume

The spec-review judge (FAFF-922, `faff contract spec-judge-verdict`) weighs the standing objections and
rules ship / escalate / keep-going before a live prep-review loop parks (`faff-prep/SKILL.md:194`). It is
wired as the would-be-park interceptor inside that loop: it fires only at the point a live loop is about
to park, off the current round's evidence bundle (`faff-prep/SKILL.md:194`, `:196`, `:198`). There is no
path that applies it to a park already on disk.

Consequence: a run that resumes carrying a `reject-approach` (or any needs-human) spec-review park
carries it forward without re-entering the review loop, so a judge wired after the park was recorded
never weighs it. The judge cannot reduce the existing parked backlog; it only helps future would-be-parks.

Evidence, `run-20260819-142731-lights-out`:

- `gk-20260819-weudrt` parked at epoch 15 (Aug 25) before any `adversarial.spec_judge` config existed.
  The `spec_judge` block was added Aug 29 (`git blame` shows `.faffrc.yaml:95` uncommitted). So at park
  time the judge was off, and per the SKILL the would-be-park "with the judge off ... downgrade to
  needs-human and park" (`faff-prep/SKILL.md:190`).
- Epochs 16 through 18 carry the park forward and do not re-run the gate (epoch-16 run-end note: reviewer
  transport unreachable in cage, L4 bars override/re-spec of a converged spec).
- The scratch dir confirms the judge was never consulted: the epoch-15 artifacts are all refuter-lens
  files (`backends-e15.json`, `fanout-result-e15.json`, `refutations-e15.json`, `round-e15.json`,
  `verdict-block-e15.txt`, `aggregate-e15.err`). There is no `spec-judge-verdict` block and no judge
  evidence bundle under `gk-20260819-weudrt/spec-review/`.

Two limits compound this, stated so the judge is not over-trusted to clear parked work:

- Even a re-run judge cannot accept weudrt. The deterministic accept-bar coerces a judge `accept` to
  `park-needs-human` whenever a standing `infosec` objection at major or above exists
  (`faff-prep/SKILL.md:200`, `infosec_major_free_latest == false`). weudrt carries a live infosec major
  (the fail-open limiter path). The judge's only non-park moves there are escalate or keep-going.
- L4 does not autonomously re-run the gate on a converged spec (the epoch-16 note), so on resume there is
  no live loop for the interceptor to sit in.

Fix / investigate: on resume, a carried spec-review park with a conclusive stored verdict and its round
records should be eligible for a one-shot judge pass before it is re-carried. Assemble the evidence bundle
from the stored `round-<n>.json` plus standing objections (the `faff spec-judge-evidence` inputs already
exist on disk), dispatch the judge once, and route on its ruling under the same accept-bar. This lets a
judge wired after a park still rule on it, instead of requiring a full gate re-run the level bars. It
would not change weudrt (the infosec-major floor still coerces to park), but it would clear the class of
parked deadlock whose only standing objection is design taste with no blocker and no infosec major.

Ref: `faff-prep/SKILL.md:194`, `:196`, `:198`, `:200`, `:190`; `contract-defs.js:450` (spec-judge-verdict,
FAFF-922); `spec-judge-evidence.js`; `run-20260819-142731-lights-out/gk-20260819-weudrt/park-record.json`
(epoch-15 park, infosec major standing) and its `spec-review/` scratch dir (no judge artifact);
`.faffrc.yaml:95` (spec_judge block, added Aug 29, uncommitted).

## P1: The code-review deadline is sliced below the per-attempt timeout, so a slow-but-working local backend is truncated to empty and the whole mandatory chain fails closed

The L4 code-review slot (`faffter-dark-adversarial-review`, `review-call.mjs`) is passed both
`--timeout` and `--deadline`. The deadline is a global wall-clock budget sliced per backend
(`deadline / backend-count`); each attempt is clamped to `min(timeout, slice-now)`. With a 3-backend
chain and the SUT's `.faffrc.yaml` (`adversarial.timeout: 900`, `adversarial.deadline: 1800`), the
per-backend slice is `1800 / 3 = 600s`, which is **below** the 900s per-attempt timeout. `review-call`
itself warns this on stderr every run: "timeout 900s x ~6 worst-case (~5400s) >= per-backend budget
600s ... may be cut short; lower this backend's timeout or raise --deadline."

Effect: the primary local backend (`spark-qwen`, a ~27B at ~22 tok/s, TTFT 42-74s) cannot finish a
`max_tokens:12000` review inside 600s, so it is cut off mid-generation and returns empty content,
labelled `malformed (empty content) -> advancing (exit 10)`. The chain then advances to the fallbacks;
if they also fail (see the next finding) the terminal verdict is exit 10 -> `needs-human`, and at L4 a
no-opinion mandatory review fails closed (park), never ship-skip. Built, gated, AC-verified work is
parked for want of a review the pipeline truncated itself.

Proof this is the slice, not the model: the **same** `spark-qwen` backend served this epic's
**spec-review** successfully three rounds running (it is the recorded `pinned-reviewer.json`).
spec-review passes `--timeout` only and sends no `--deadline` (see the adversarial-deadline/timeout
asymmetry already noted), so there it runs to the full 900s and completes; code-review clamps it to 600s
and it empties. One backend, two slots, opposite outcomes, decided entirely by the deadline slice.

The `.faffrc.yaml` comment on `deadline` claims "above timeout so a long primary attempt still leaves
the fallback chain room" — that reasoning is inverted for a multi-backend chain: the slice, not the raw
deadline, is what binds each attempt, and `1800 / 3 < 900`.

Fix: size the code-review deadline so the per-backend slice is at least the per-attempt timeout, i.e.
`deadline >= timeout * backend-count` (with 3 backends and timeout 900, deadline >= 2700), or drop
`--deadline` for code-review and let `--timeout` govern as spec-review does, or lower the slow backend's
own `timeout`. Better: `review-call` already computes the "slice < timeout" condition it warns about;
at L4 it could treat a self-truncated (deadline-clamped) empty as a transport/availability outcome
distinct from a model that genuinely returned nothing, rather than folding both into `malformed`.

Ref: `run-20260829-100405-lights-out/gk-20260829-u9qzgx/review/round1-stderr.log`, `round2-stderr.log`
(the budget warning + "malformed (empty content) -> advancing"), `round1-exit.txt`/`round2-exit.txt`
(`REVIEW_EXIT=10`), `run-round1.sh` (`--timeout 900 --deadline 1800`), `review/backends.json` (3-backend
chain), `spec-review/pinned-reviewer.json` (same spark-qwen served spec-review clean);
`faffter-dark-adversarial-review/review-call.mjs`; `.faffrc.yaml` `adversarial.timeout`/`deadline`.
Related: the deadline/timeout asymmetry memo and the earlier "streaming idle-hangs against a buffering
backend" P1.

## P1: The whole code-review fallback pool is fragile — one local backend empties out structurally, one free backend is quota-capped — so a single truncation parks the run

Beyond the slice truncation above, the other two code-review backends failed independently in the same
TTL park, so the chain had no healthy member to fall through to:

- `openrouter deepseek/deepseek-v4-flash-0731` returned **empty content even in isolation**: an isolated
  single-backend diagnostic ran it alone, `reasoning_off`, minimal context, `--timeout 400`, and it
  still produced `non-findings output (empty content) (exit 10)`. So this is not the deadline slice; the
  backend returns an empty content field regardless of budget. Likely a response-shape mismatch (content
  delivered in a reasoning channel the transport does not read) or a wrong/unsupported model id. Unusable
  as a reviewer until diagnosed.
- `gemini models/gemma-4-31b-it` returned **HTTP 429 quota-exceeded** (exit 5) on every attempt across
  both rounds. Free-tier quota is exhausted; dead until reset or a paid key.

So the fail-closed park was over-determined: primary truncated (config), fallback-1 empty (structural),
fallback-2 rate-limited (quota). A reviewer pool where the primary is timing-fragile, one fallback is
structurally broken, and the last is a rate-limited free tier gives the mandatory L4 gate no reliable
member, and any single-backend hiccup parks otherwise-shippable work.

This restates, on the code-review side and with fresh evidence, the standing "guard against a reviewer
that can only ever reject" / reviewer-stability concerns, but the failure here is availability, not
calibration: the backends did not judge harshly, they produced no judgement at all.

Fix: give the code-review slot at least one reliable, correctly-shaped backend (a paid/hosted model
whose response shape `review-call` parses) as primary or guaranteed fallback; verify `deepseek-v4-flash`'s
model id and OpenRouter response shape before trusting it as a reviewer; treat the gemini free tier as
best-effort only. Separately, `review-call` distinguishing a self-truncated empty (retryable/availability)
from a genuine empty (backend broken) would stop one config-truncation from consuming the whole chain.

Ref: `run-20260829-100405-lights-out/gk-20260829-u9qzgx/review/diag-stderr.log` (deepseek isolated,
`--timeout 400`, "produced non-findings output (empty content) (exit 10)"), `diag-backend.json`,
`diag-output.md` (0 bytes); `round1-stderr.log`/`round2-stderr.log` (gemini HTTP 429 exit 5);
`review-verdict.json` / `park.md` (`adversarial_outcome: reviewer-pool-unavailable`, terminal exit 10 ->
needs-human); `.faffrc.yaml` `adversarial.refs`.

## P1: L4 drive cost is dominated by per-call context size, not call count or cache churn — ~184k cached tokens re-read per call to emit ~850 output tokens

Measured over `run-20260829-100405-lights-out` (clean-PRD mint, one epic shipped, one parked), drive
session `225c9b53` plus its 11 build/producer subagent transcripts, 10:04-13:34 (3h30m):

| Metric | Value |
| --- | --- |
| API calls (assistant turns with usage) | 1,349 |
| cache_read per call | avg 183,998, median 115,478, max 582,874 |
| output per call | avg 847 |
| cache_read : cache_write ratio | ~30 : 1 (248.2M read vs 8.3M write over these transcripts) |

The profile: the drive re-reads a book-sized context (115-184k tokens) every turn to emit a paragraph
(~850 tokens). Caching is working well (30:1 read:write, so the prefix is stable and reused, not
thrashing); the cost driver is the **size** of the re-read context, not churn and not an excessive call
count. `faff economics` prices the full run (drive + all build subagents) at ~680M tokens / ~$605 at the
Opus map rate; a direct parse of these 12 transcript files sums to ~258M (the balance is subagent
transcripts economics also counts). Either way the per-call shape is the robust, actionable figure.

The lever is per-call context. This is the same mechanism as the P0 at the top of this file (spec-review
injects the entire faff `SKILL.md` as reviewer context; removing it took one prompt from ~67K to ~8.3K
tokens). If the drive and its subagents each carry the full gateway `SKILL.md` + spec + PRD + growing
history on every call, ~115k/call is the result. Shrinking the median context from ~115k toward ~30-50k
would cut the token bill roughly 2-3x on a run of this length.

Note also that the token-budget governor did not bind: `.faffrc.yaml` sets `budget.tokens: 300000000`
with `at_ceiling: stop`, and `faff budget check` reported only ~74K spent with `breached: []` while
`faff economics` reported ~680M consumed. The two accounting paths disagree by four orders of magnitude,
so the 300M ceiling was inert and the run ran ~2.3x past its nominal token cap without the stop firing.
`budget check` appears to meter only a narrow slice (external attempts) while `economics` reads the real
Opus transcript spend. If a hard token/dollar stop is wanted on an unattended drain, the ceiling as
configured does not deliver it (a `budget.cost` dollar ceiling is the FAFF-427-recommended governor, but
it depends on the same accounting path binding).

Fix / investigate: shrink per-call context (do not inject the full `SKILL.md`/gateway into every drive
and subagent call; carry only the slice each call needs, per the top P0); and reconcile `faff budget
check` with `faff economics` so a configured `budget.tokens`/`budget.cost` ceiling actually binds against
real spend.

Ref: drive transcript `~/.claude/projects/-Users-shftwst-workspace-shftwst-faff-p1-link-shortener-l4/225c9b53-*.jsonl`
(+ `225c9b53-*/subagents/*.jsonl`), usage fields per assistant turn; `faff economics --run-dir
run-20260829-100405-lights-out --by class` (~680M / ~$605, reconciles=true) vs `faff budget check`
(~74K spent, breached []); the top P0 (SKILL.md injection, 67K->8.3K).
