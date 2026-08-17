# Findings — P1 link-shortener SUT (L4 lights-out exercise)

Date: 2026-08-15. SUT: git-only link-shortener micro-service, `.faffrc.yaml` dialled for L4
(adversarial `review` + `spec_review`, budget ceilings, `automation_default: opt-out`).
Destination: FAFF workspace, for full-context examination.

## Run outcome (context for the findings)

The L4 lights-out chain never executed the pipeline. `faff lights-out` armed a clean L4 run
(8/8 guardrails), but the `claude -p "/faff-beep-boop"` drain ran as **L3**: `FAFF_RUN_DIR` reached
it empty, so it minted its own L3 ledger and treated the armed L4 ledger as a stale prior run. An
L3 run skips section 0a; with the PRD still undecomposed there were no eligible tickets, so it
short-circuited and architecture -> env -> evaluate (B1 to B3) were never reached. The empty
`FAFF_RUN_DIR` traces to the broken capture snippet in the guide, not a runner defect — `FAFF_RUN_DIR`
is the intended, documented handoff handle (filed as FAFF-807; see **Launch handoff — resolved**).

Findings 1 to 3 were surfaced from the skill text plus an earlier interactive prep attempt on the
same SUT, not from a completed L4 run; Finding 6 is the pipeline-arc gap. The original Findings 4
and 5 were a misdiagnosis of the launch handoff and have been removed (see the resolved section).

Cage/permissions note (operator, not a faff bug): the drain must run in the cage (`claude-box`).
Under `claude-box` the drain is the top-level caged agent, which already runs with permissions off;
a *nested* `claude -p` (only in the single-cage launch variant) still needs
`--dangerously-skip-permissions` or the faff CLI is gated per-call.

## Spec-stage findings

### Finding 1 — No autonomous `/faff-plot` re-entry on a mid-prep `methodology reject-approach` (L4)
Status: confirmed from faff-prep routing text.
Up-front decomposition works: at L4, beep-boop section 0a run-start returns `plan` on thin PRD
coverage and invokes `/faff-plot --autonomous` (self-mints an L4 ledger, recurses to first-slice
epics + admitted PRDRs). The gap is the reactive path: a spec-review `methodology reject-approach`
raised DURING prep has no autonomous route. faff-prep sends it to human-interactive `/faff-plot`
and says so, "no autonomous plot re-entry seam exists". A slice that reaches prep still too big
parks for a human rather than being re-sliced autonomously, contradicting the L4 premise that
breaking work into releasable iterations is automated.
Fix: wire faff-prep's L4 `methodology reject-approach` to the `/faff-plot --autonomous` seam
run-start's `plan` verdict already uses; keep the human park at L1 to L3.
(Correction: an earlier draft claimed no autonomous plot seam exists at all. Wrong. The up-front
seam exists; only the reactive-mid-prep one is missing.)

### Finding 2 — `multi-lens reject-approach -> plot wins` strands design-lens objections (prep)
Status: confirmed from faff-prep routing text, observed on the interactive prep attempt.
When spec-review returns `reject-approach` with several objecting lenses including methodology,
faff-prep routes the whole verdict to plot ("higher altitude wins"). Plot can only address the
scope/methodology objection; the architectural/infosec/QA objections are prep-level (revise-in-place)
and are carried to plot, which cannot fix them, so they are effectively discarded.
Observed: an over-scoped MVP spec drew architectural (CHAR(7) vs TEXT; /healthz liveness-only vs
readiness), infosec (open-redirect never named as an accepted limit), and QA (a non-born-verifiable
DoD line) objections alongside the methodology one. All routed to plot and lost.
Fix: split the routing so the methodology/scope objection drives the plot re-slice while the
design-lens objections feed a prep revise loop on the resulting slices (or re-raise at re-prep).

### Finding 3 — `dod classify` misses a non-born-verifiable DoD line (eval)
Status: observed on the interactive prep attempt.
A born-verifiable-DoD SUT still shipped a non-born-verifiable DoD line, "no timestamp comparison
happens in the api": an internal-code prohibition with no HTTP oracle. With aligned clocks in one
compose stack, a `time.Now()`-in-Go build passes every scenario, so nothing exercises it.
Deterministic `faff dod classify` did not flag it; only the adversarial QA lens did. This dents the
premise that a DoD can be 100% born-verifiable with zero needs-human punts.
Fix: add a born-verifiability lint to `dod classify` that flags any DoD item which is neither a
Given/When/Then scenario nor a MUST/comparator assertion over an observable (mirror the form-check
`faff prd validate --strict` already applies to PRD acceptance criteria).

## Launch handoff — resolved (was Findings 4 and 5)

The earlier Findings 4 and 5 read the launch handoff as a faff defect. On investigation both were
wrong:

- **`FAFF_RUN_DIR` is the intended handle, not a fragile accident.** `faff lights-out` prints the
  run dir and the drain adopts it via `FAFF_RUN_DIR`; this is the documented launch
  (`docs/guide/unattended.md`) and the shape the tested `operations/ci/l4-watcher.yml` uses. The run
  degraded because the var arrived empty, which traces to the broken capture snippet in the guide
  (`sed -n 's/^run dir: //p'` matches no real output) — filed as FAFF-807, not an auto-adoption gap.
  The proposed auto-adopt-newest-ledger fix also cuts against the explicit design ("never an
  environment sniff"; the guard is the ledger `level: L4`).
- **Appetite is already ledger-authoritative.** `faff lights-out` stamps `dial_profile.appetite:
  full` into the L4 ledger at mint; the `FAFF_APPETITE=full` on the printed launch line is a
  deliberate belt-and-braces fast-path, documented as such in `lib/lights-out.js` ("belt; the ledger
  is the brace"), not a redundant requirement. The behaviour Finding 5 asked for already ships.

Operationally the handoff is closed on this SUT: `FAFF_RUN_DIR` is forwarded into the drain cage via
`CLAUDE_BOX_EXTRA_VARS`, and the default worktree root (`$HOME/.faff/worktrees/<repo>`) already
clears the L4 isolation floor — see `RUN-L4.md`.

## Pipeline-arc findings

### Finding 6 — L4 lights-out on a greenfield PRD is two arm cycles, not one plan-then-build run
Status: confirmed from beep-boop section 0a + faff-plot stop rule + `prdr coverage` semantics.
Section 0a reads `.covered` once at run-start, before plot runs. On a fresh PRD with no PRDRs
`.covered` is false (`computePrdCoverageVerdict`: a PRD goal no live PRDR cites is uncovered), so
run-start returns `plan`, beep-boop invokes `/faff-plot --autonomous`, and then STOPs ("do not
proceed to step 1 — decompose-only: this run does not also work the build queue"). plot writes the
first-slice epics (Backlog, `faff-jot-intake`) and authors PRDRs citing the goals, which flips
`.covered` to true — but only for the NEXT run. So reaching the build lanes takes a second
arm-and-drain. For a lights-out factory pointed at a product PRD, plan-then-build in one run is the
reasonable expectation; the split quietly needs a human to re-arm between decompose and build,
which breaks the out-of-the-loop premise for exactly the greenfield outward-repo case L4 targets.
Fix (mechanism, cheap): on the `plan` branch, after `/faff-plot` returns, re-read coverage; if now
`.covered` (plot authored PRDRs citing every goal), fall through to step 1 (tidy) -> prep queue
(which already consumes the `faff-jot-intake` epics plot minted) -> build, instead of STOP. No new
build machinery — the epics are already shaped for prep pickup; only the section 0a STOP moves.
Deferred (nice-to-have, a future iteration — note now, do not build yet): the build side has
adversarial gates (review, code-blind holdout, sentry, merge-gate); the plan side has only
structural gates (the L4 topology-write envelope, containment check, PRDR yagni arbitration,
reversibility stamp) and no adversarial "is this the right decomposition / first slice /
architecture premise" lens. Today the human waking to the roadmap is that check. Collapsing to one
run removes it, so a wrong decomposition ships a first slice confidently wrong at an altitude no
build-side gate catches (the discovery-brief-framing failure, one level up). Before the fall-through
becomes the default, add a plan-side adversarial/confidence gate (a plot-side analogue of
spec-review, or a confidence bar that keeps thin/low-confidence decompositions two-phase and lets
high-confidence greenfield go single-run). This is an autonomous-posture change — hold it behind the
eval sweep.
Captured on faff FAFF-499 (whole-loop proof: trigger -> plan -> converge -> drain) as a design
comment; the workaround for this proof is to decompose interactively before arming (see `RUN-L4.md`).

## PRDR-admission findings (from a completed `/faff-plot --autonomous` run)

Context: RUN-L4.md Stage 1 was run for real in-cage this time (not derived from skill text) —
`faff run-start` returned `plan`/`coverage-thin`, the agile-delivery methodology recursed
1 initiative -> 2 projects -> 4 first-slice epics cleanly (no findings at any level), and the
skeleton wrote to `.faff/intake/2026-08-15-link-shortener-roadmap.md`. The run stalled at Step
5c (PRDR admission), giving two new, concrete data points beyond Finding 6's premise.

### Finding 7 — no shipped transport for the `yagni-judge` Phase-2 adversarial challenge
Status: confirmed — attempted for real, no conforming call site exists.
`/faff-plot --autonomous` Step 5c's upper-gate arbitration requires "the `review` (adversarial-review)
slot challenges it with a *different* model -> `--challenge survived|overturned`" as Phase 2. The
configured `review` slot (`faffter-dark-adversarial-review`) ships exactly one adversarial-call
transport, `review-call.mjs`, shaped for code-review diffs: it takes `--diff FILE` +
`--system FILE` and expects `### <severity>:` findings sections back — there is no `yagni`/
`prdr` output, prompt, or CLI shape in its `SKILL.md` at all (its only other reused seam is the
distinct, separately-named "ADR drift challenge" for `faff adr admit --challenge`, which is
prompt-shaped for {old Decision, new Decision, why} -> a closed challenge-outcome enum, not
{AuthoredPrdr, PRD goals, Phase-1 proposal} -> survived/overturned). A caller — this run
included — has nothing to invoke that both (a) genuinely calls the configured `nvidia-glm`/
`gemini-gemma` backend and (b) returns the survived/overturned shape `faff prdr yagni --challenge`
consumes. This run substituted an ad-hoc independent-subagent dispatch to keep the arbitration
honest, which is a reasonable operator workaround but not what the skill contract promises.
Fix: give `faffter-dark-adversarial-review` (or `faff prdr yagni` itself) a `yagni-challenge`
CLI/prompt path — mirror the existing `adr-drift` seam's shape (a narrow prompt, a closed output
enum, `faff engine call`-or-equivalent transport) rather than overloading `review-call.mjs`'s
diff-findings format.

### Finding 8 — a genuinely ambiguous goal↔PRDR mapping can leave `.covered` permanently false, not just delayed a run
Status: observed on this run; sharpens Finding 6.
Finding 6 frames the two-arm-cycle gap as a timing issue (coverage flips "on the next run"). This
run shows a case where it may not flip at all without a human: PRDR 0001 (P0, the entire
functional MVP) was authored citing PRD goal 1 alone while its DoD honestly covered all 5 goals —
a shape any single-PRD-goal citation model struggles with when a project is bigger than one goal —
and the Phase-2 adversarial skeptic correctly overturned it on exactly that mismatch (declared vs.
actual scope). PRDR 0002 (P1) had no PRD goal to cite at all (P1's requirements sit outside the
PRD's stated Goals section) and was honestly flagged `needs_human` rather than force-fit. Both are
correct, working-as-designed gate behaviour, not bugs — but the consequence is that `faff prdr
coverage` stayed `false` after a full, clean recursion with zero methodology findings, meaning
Finding 6's proposed "re-read coverage after plot, fall through to build if now covered" fix would
have found nothing to fall through to on this SUT. A goal-set/PRDR-shape mismatch (one project
serving several goals; a project serving none) is not an edge case here, it is the modal case for
a small, tightly-scoped PRD.
Fix (needs design, not just mechanism): either allow `prdr_goal` to be a list so one PRDR can
honestly cite everything its DoD delivers, or have `prdr-author` default to per-goal PRDR
granularity (one PRDR per served goal) instead of per-project, so citation width matches DoD
width by construction instead of by adversarial luck.

### Finding 9 — `adrField` silently steals the next section's content when a metadata field is left blank
Status: confirmed, root-caused, reproduced.
`faff prdr new --prd-goal ""` (the honest representation for PRDR 0002's low-confidence
"no PRD goal fits" case) writes `- **PRD-goal:** ` with nothing after the colon. Reading it back
via `faff prdr list --json` returned `"prd_goal": "## Context"` — the heading text of the
*next* section, not the empty string. Root cause in `bin/lib/adr.js`'s shared `adrField(text,
name)` (used by `adr`/`prd`/`prdr` alike): the regex
`` ^[\s>*-]*${name}[\s*]*:[\s*]*([^\s*].*)$ `` runs with `mi` flags only (no `s`/dotall), but
`\s` inside a character class matches newlines regardless of the `m` flag — so when a field's
value is blank, `[\s*]*` after the colon consumes through the trailing space, the line break, and
the following blank line, then `([^\s*].*)` happily anchors onto the first non-blank,
non-asterisk character it finds next, which is the `#` of the following `## Context` heading, and
captures that whole line. Any deliberately-blank field (a `needs-human` PRD-goal being the
concrete case here, but this is generic to every `adrField`-read field in ADR/PRD/PRDR bodies) is
silently corrupted into whatever text happens to follow it in the document — a correctness bug
with a silent-miscoverage tail risk: if a heading or subsequent line ever coincided with a real
PRD goal string, `faff prdr coverage` would misattribute coverage to a PRDR that never actually
claimed that goal. Worked around on this SUT by writing a non-blank placeholder
(`(none — needs human, see Context)`) instead of leaving the field truly empty.
Fix: anchor the value capture to the same line only — bound the middle `[\s*]*` to
non-newline whitespace (e.g. `[ \t*]*`) so a blank field correctly yields `null`/`""` instead of
reaching into the next line of the document.
