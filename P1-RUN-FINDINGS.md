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

## Third drain — 2026-08-19 (Opus, L4), after the deadline / heartbeat / backend tuning

Ledger `run-20260819-142731-lights-out`. Furthest any drain has reached, but it **stopped without a
build**, parked resumable. Terminal `success` result at 47 turns, ~48 min, $21.69, ~13-21M of 300M
tokens, 0 of 30 build attempts. What completed: plot decomposed the PRD into a linear 5-epic chain
(skeleton -> mint -> redirect -> TTL -> acceptance) and authored 3 PRDRs, and this time the run
**landed them on `main`** (commit `04d4590`), not on an unmerged branch. Prep produced a
high-confidence root-epic spec and reached the adversarial spec-review gate. No build lane fired.

### Finding 1 — recurred, and is again the stopper (different trigger, same root cause)

Confirmed from `run.log`: the final result record is `subtype: success`, and the closing message is
"The spec-review re-run is now underway in the background on the fixed backend ... I'll pick up when
it completes." The drain launched the spec-review re-run as a background step and ended its `-p`
turn expecting to resume when it finished. Headless `-p` has no scheduler: ending the turn exits the
cage, and nothing picked the review back up (round-4 fan-out left an empty result). This is the same
failure as the first drain (end the turn expecting an auto-resume that never comes), reached by a
different path (backgrounding a critical-path step rather than "waiting out" a rate limit). It
confirms the launcher-side fix is the one that matters: a single `-p` shot cannot hold a greenfield
plan-then-build to completion; the drain must be wrapped in an explicit resume loop
(`claude-box -r <id>` until the ledger closes), or the drain must never end a turn on a pending
in-turn step.

### Finding 2 — beaten, with a caveat about which backend actually served

No HTTP 429 anywhere across four review rounds, the acute failure that killed the first drain did not
recur. Caveat: `studio-qwen` was configured with an `https://` host but ollama serves `http://`, so
the primary reviewer calls failed and rounds 1-3 ran on the gemini fallbacks (`gemma`, `gemini-paid`),
not on studio-qwen. The mid-run scheme fix (`https` -> `http` on both studio backends) only brought
studio-qwen online for the round-4 re-run. So "no 429" is real but the local primary was not the
thing carrying the review until the very end, the paid gemini fallback absorbed it.

### Finding 7 — recurred harmless, and the earlier fix targeted the WRONG knob

The detached poller tripped `wall-clock-runaway` at 14:50:23 on a stale heartbeat
(`heartbeat_age_secs: 907`, `tripped_on: heartbeat-staleness`), setting `owner.status:
aborted-resumable` and `disposition: needs-attention (sentry-abort)`. It did **not** halt the run: the
trip is `intervention: abort` but `authority: channel-D-only`, `detection_trust.trusted: false`,
`disposition: reconcile-only` (because `FAFF_INTEGRITY_BOUNDARY` is unset -> no-declaration), and the
reconcile check verified the ledger intact. The drain ran straight through it (tidy, prep, and all
spec-review rounds happened after 14:50).

Correction to the earlier hardening: the abort record shows `stall_window_secs: 900`, so
`FAFF_RUN_HEARTBEAT_STALE_SECS=7200` did nothing for the poller. That env var is honoured only by the
cooperative `faff sentry check` (`sentrycheck.js`); the **detached poller** reads its window from the
config key `sentry.stall_window_secs` (`sentry.js:301`, default 900). The correct fix is
`sentry.stall_window_secs: 7200` in `.faffrc.yaml` (the `sentry` namespace is writable), not the env
var. Interaction to remember: the `reconcile-only` disposition is what keeps this false abort
harmless; if `FAFF_INTEGRITY_BOUNDARY` is ever declared the abort becomes trusted and could halt a
healthy run at the between-units checkpoint, so `sentry.stall_window_secs` must be widened BEFORE any
integrity boundary is declared.

### Finding 8 — commit signing blocked every git-only commit (host-environment, not faff)

The drain found that global `commit.gpgsign=true` could not be satisfied: the ssh signing key is
passphrase-locked and undecryptable in the cage, so every git-only commit (specs, PRDR landings,
merges) failed. It worked around this by setting a local `commit.gpgsign=false`, which unblocked the
commits and let the three Accepted PRDRs land on `main`. The whole repo history is unsigned, so the
local override is consistent, but it is a host-environment gap the drain had to self-heal. Fix on the
operator side: either provide a decryptable signing key in the cage or set `commit.gpgsign=false` for
this repo up front so the drain does not spend a turn diagnosing it.

### Finding 9 — ollama tailnet backends must be `http://`, not `https://` (config)

`studio-qwen` and `studio-north-code-mini` were configured at `https://studio...:11434`, but the
ollama server serves plain `http` on that port, so every call to the local primary failed until the
scheme was corrected to `http://` mid-run. This is the same class as Finding 2's backend-capacity
issue: a misconfigured primary silently degrades the review onto the fallback chain. Fix: pin the
studio ollama backends to `http://` in `.faffrc.yaml` (done mid-run; keep it).

### Finding 10 — the L4 review never had a working strong reviewer; the reviewer context size is the cost/latency driver

Status: diagnosed post-run by replaying the exact spec-review request against studio-qwen directly.
Across all 12 lens-rounds of the third drain, `studio-qwen` (the intended strong local primary) served
zero reviews and `gemini-gemma` was HTTP-429 the whole time, so every objection that parked the run
came from the last fallback, `gemini-3.5-flash-lite` (the weakest paid model). Its blockers were a mix
of a couple of legitimate points (unauthenticated `/healthz` metadata disclosure; DSN log redaction)
and several over-strict or invented criticals (Go 1.22-vs-1.23 pedantry against a PRD example; a
"DSN -> arbitrary local file inclusion + command injection" critical predicated on the attacker
already owning the container env; a faff-internal ADR-promotion process objection). The park is a
low-confidence artifact of a single weak reviewer, not a verdict from the intended diverse panel.

Replaying the architectural lens directly established why qwen never served, a chain of causes:
1. `https://` scheme -> TLS handshake failure (`EPROTO ... wrong version number`); fixed to `http://`.
2. With `http://`, qwen is reachable (200 in 0.06s), the model is served (`qwen3.8:27b-mlx`), a trivial
   non-streaming chat returns in ~3s, and `think:false` IS honoured. But the real spec-review call goes
   through `review-call.mjs`, which uses `stream:true`; the studio MLX server buffers rather than
   flushing incrementally, so on the real prompt it sends no bytes for the full 900s and review-call's
   idle-timeout kills it with zero output.
3. The real prompt is ~296KB (~76K tokens), and ~293KB of that is faff's own `SKILL.md` passed as
   reviewer context. Prompt-eval of ~70K tokens on a 27B MLX model dominates: a direct NON-streaming
   replay (`stream:false`, `think:false`) also hit the 900s (15-minute) cap with zero output. So this
   is not merely a streaming/buffering bug, qwen genuinely cannot produce one refutation of this
   prompt within 15 minutes on the studio hardware. (No `prompt_eval_count`/`eval_count` could be
   captured because no response ever completed.) The context size, not the spec, is the cost and
   latency driver, and it is re-evaluated on every lens and every round (4 lenses x 3-4 rounds).

Exact prompt size (from a north-mini replay that DID complete): 67,008 input tokens, 1,714 output.
Cost of one review call at hosted rates ($0.448 / $1.408 / $0.0832 per Mtok in/out/cache-read): cold
~$0.032, cached ~$0.008 (cache-read cuts the input ~5.4x). A full round is ~1 cold + 3 cached ~$0.056;
a 3-4 round epic review ~$0.10-0.14 if the cached SKILL/PRD/PRDR prefix survives the spec revisions.

Second local model tried against the identical prompt (`north-mini-code-1.0:mlx-mxfp8`): it DID
complete, in 419s (~7 min), but 321s of that was prompt-eval of the 67K-token context (output was only
79s / 1714 tokens). So the ~293KB `SKILL.md` context, not the model, is the ceiling: even the smaller
model spends 5+ minutes just ingesting it, which at 4 lenses x 3-4 rounds is impractical. Worse, the
oversized context degrades review QUALITY: north-mini's top "critical" objected to faff's own first-run
/ gateway-load onboarding semantics (text from the injected `SKILL.md`), not to the link-shortener spec
under review, the reviewer could not tell the faff manual from the spec. This is independent
confirmation that trimming the reviewer context is the highest-value fix, for latency, cost, AND the
signal-to-noise of the verdict.
Root cause pinned: the spec-review slot injects `--context plugin/skills/faff/SKILL.md` into every
lens (`faffter-dark-spec-review/SKILL.md` line 84). That gateway manual is 261,739 bytes, 86% of the
whole prompt; the actual review material (spec 27,907 + PRD 3,561 + PRDR 2,394 + lens brief 2,013) is
only ~36KB. A one-shot refutation does not need faff's internal rulebook, and injecting it is what
caused every observed failure: qwen 27B timed out ingesting it, north-mini spent 5 min on prompt-eval
and refuted faff's own onboarding text, and qwen3-coder silently truncated to its 16K context window
and emitted the WRONG faff contract (a prdr-yagni admit instead of an architectural refutation).

Proven fix: re-running the identical architectural request against qwen 27B with the faff `SKILL.md`
dropped from context (prompt 67K -> 8.3K tokens) turned a 900s timeout into a clean completion in
137s, returning an on-point `## Refutation — architectural / No architectural objection` about the
actual spec. Cost per call fell from ~$0.032/$0.008 (cold/cached) to ~$0.0037/$0.0007. One change fixes
latency, cost, truncation, and signal-to-noise together.
Fix (do this first): remove `--context plugin/skills/faff/SKILL.md` from the `LensRequest` argv in
`faffter-dark-spec-review/SKILL.md` (and the equivalent in `faffter-dark-adversarial-review`). A lens
should receive only the spec (`--diff`), the PRD/PRDR and any repo files the spec names (`--context`),
and its lens brief (`--system`). Second, independently: give the review chain a capable primary that
is not `gemini-3.5-flash-lite`; if a local MLX backend is kept, route it non-streaming (its buffered
responses break the streaming idle-timeout).

### Finding 11 — the spec-review convergence loop has an unstated dependency on reviewer stability that the fallback-chain design can silently violate

Status: reasoned from the loop mechanics + the third drain's per-round backend records.
The prep<->review loop revises a spec across rounds and decides whether to grant another round via the
Finding 6 convergence signal (`spec-review-convergence.js`): grant iff the total objection count is
**strictly decreasing** round-on-round, the latest round is blocker-free, and **no new lens starts
objecting** (`no_churn`). Every one of those signals assumes the SAME reviewer is judging across
rounds. The revise loop is "reviewer objects -> author fixes -> reviewer confirms/narrows"; a
different model in a later round does not confirm the prior round's fixes, it raises its own fresh
critique, which spikes the count and lights up lenses that were quiet before. The convergence detector
reads that as churn / non-convergence and forces the loop-cap park. Swapping reviewers mid-loop almost
guarantees the gate never clears.

The hazard is already latent in the design: the adversarial slot resolves a **fallback chain** and
re-runs `faff adversarial-backends` **per round** (the third drain left distinct `round-2-backends.json`
/ `round-3-backends-served.json`), and nothing pins the round-1 *serving* backend for later rounds. So
a **flapping primary** (a 429 or timeout on round 2 but not round 1) silently drifts the serving
reviewer — round 1 primary, round 2 fallback, round 3 primary again — and each drift resets the
objection baseline and breaks convergence. This is the same instability class as Finding 2, now shown
to also poison the loop's ability to converge, not just a single round's verdict.
Implication for the reviewer choice: the primary must be reliable enough to serve **every round of a
loop** without dropping to a fallback, not merely good per call. That disqualifies the flaky local MLX
path (unpredictable timeouts drop it to a fallback mid-loop) and argues for a reliable hosted primary,
or at minimum **pinning the round-1 serving backend for the duration of a spec's review loop** (the
slot already records "backends-served", so the hook exists). Keep the same reviewer across a spec's
retry rounds; treat "won't reliably serve all rounds" as disqualifying for the primary slot.

## Fourth drain — 2026-08-20 (Opus, L4 resume), first build reached; blocked only at merge

Ledger `run-20260819-142731-lights-out`, **resumed** (epoch 1) from the third drain's
`aborted-resumable` state via `faff lights-out --resume` inside the cage (the resume, like the mint,
is a cage operation — running it on the host refuses on container-check / budget-metering, which are
host artefacts, not real failures). This is the first drain to reach a build, and it validated the
re-synced tool fixes end to end. ~85 min, $35, ~9.25M cache-read tokens. Outcome
`all-remaining-parked`: 0 shipped, 1 parked (root epic at merge), 4 blocked (linear chain). Clean
terminal, owner `done`, runcheck clean.

### What the resume proved (the fixes work)

- **Finding 1 resolved.** No turn-ending stall this time; the run drove to a clean terminal and
  reported its blocker. The new `faff inflightcheck` Stop hook (refuses a turn-end with a dispatch in
  flight) and the review-outage hold-and-resume path did their job.
- **Findings 6 / 10 resolved — the spec-review gate that parked every prior run cleared.** With the
  faff `SKILL.md` no longer injected as reviewer context (the P0 fix, now live in the cage), round 1
  raised *grounded* objections about the actual spec (stack over-specification, DSN redaction, a
  structural-vs-functional persistence oracle), the drain hardened the spec in place, and **round 2
  returned `approve` on the full four-lens panel**. Grounded objections, real convergence, in two
  rounds.
- **Finding 11 active.** The round-1 reviewer pin (`spec-review-pin --capture`) held the reviewer for
  round 2.
- **Finding 7 held.** `sentry.stall_window_secs: 7200` prevented the false abort — the drain itself
  noted the epoch-0 abort had been the old 900s window, and epoch 1 with the 2h window did not trip.
- **The build succeeded and the env -> transport -> evaluate chain fired for the first time.** A Go
  1.23 + Postgres 16 + docker-compose walking skeleton, CI green, adversarial code review pass, and a
  code-blind holdout `meets-spec 7/7` over a real private-network evaluator container (see
  `HOLDOUT-PROOF.md`). Branch `gk-20260819-wng8an-arch-compose-skeleton`, 6 commits, unmerged.

### Where it stopped — the new blocker

The build passed every substantive L4 gate but `faff merge-gate --local --level L4` refused on the
FAFF-325 corrective-integrity leg: unset `FAFF_INTEGRITY_BOUNDARY`, `/proc/1/environ` unreadable. The
mint / `--check` path treats this as an advisory degrade (FAFF-525; RUN-L4.md says do not fabricate
one) but the merge gate is fail-closed, so a runbook-correct run builds and then cannot ship. Recorded
as the top P0 in `FAFF-ISSUES.md`. Because the epics are a linear chain, this single gate blocks all
four downstream epics too.

### Observation — the intended primary failed; the review ran on fallbacks

`glm-5.2` (nvidia, the calibrated primary the backend eval recommended) served **zero** spec-review
lenses: HTTP 429 on some, HTTP 400 "DEGRADED function cannot be invoked" on others. The review ran on
`gemma-4-31b-it` + `gemini-3.5-flash-lite`, and the pin locked onto gemma. This is Finding 2 recurring
on the *paid* tier. It did not derail the run — with the clean context the fallbacks produced a
calibrated, grounded review that still converged to approve — but the reliable primary was not
actually available, so cross-round stability rested on the pin rather than on a healthy chain.

## Environment note

On the first drain the cage session model was `claude-sonnet-5`, not Opus as `RUN-L4.md` assumes
("every stage runs on the session model, Opus in the cage"); the second drain (2026-08-18) did run on
`claude-opus-4-8`. Findings 1 and 2 both turn on judgement calls the drain made
under load (ending the turn to "wait"; fanning four lenses at once at a rate-limited backend), so the
model actually in the cage is worth pinning before drawing conclusions about autonomous posture. The
1M context window was nowhere near full at the stop, so context exhaustion was not a factor.
