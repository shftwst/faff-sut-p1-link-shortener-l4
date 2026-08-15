# Findings — P1 link-shortener SUT (L4 lights-out exercise)

Date: 2026-08-15. SUT: git-only link-shortener micro-service, `.faffrc.yaml` dialled for L4
(adversarial `review` + `spec_review`, budget ceilings, `automation_default: opt-out`).
Destination: FAFF workspace, for full-context examination.

## Run outcome (context for the findings)

The L4 lights-out chain never executed the pipeline. `faff lights-out` armed a clean L4 run
(8/8 guardrails), but the `claude -p "/faff-beep-boop"` drain ran as **L3**, treated the armed L4
ledger as a stale prior run, skipped section 0a, and short-circuited on the (correctly) empty
backlog. So architecture -> env -> evaluate (B1 to B3) were never reached. Findings 1 to 3 were
surfaced from the skill text plus an earlier interactive prep attempt on the same SUT, not from a
completed L4 run. Findings 4 to 5 are the launch/handoff gaps that stopped the L4 run executing.

Cage/permissions note (operator, not a faff bug): the drain must run in the cage (`claude-box`);
this session IS the cage, so a nested `claude -p` needs `--dangerously-skip-permissions` or the
faff CLI is gated per-call and the drain falls back to read-only filesystem reasoning.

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

## Launch / handoff findings

### Finding 4 — beep-boop does not resolve the armed lights-out run from the repo root
Status: confirmed from beep-boop skill (lines 57, 160) + the observed run.
The arm (`faff lights-out`, mints a `...-lights-out/` ledger stamped `level: "L4"`) and the drain
(`/faff-beep-boop`) share no handle except the `FAFF_RUN_DIR` env var. By default beep-boop mints
its OWN `...-beepboop-<mode>/` ledger at L3. There is no lights-out flag by design ("never an ad-hoc
`--autonomous`/`--plan` flag or an environment sniff"; the guard is the ledger `level: "L4"`), and
no auto-adoption of the newest `...-lights-out` ledger, even though the CLI already has the
`latestRunDir` primitive (`faff runcheck` uses it). So without `FAFF_RUN_DIR` the drain silently
runs L3 and abandons the armed L4 ledger; with it, the connection is one fragile env var.
Fix: have the drain adopt the newest armed `...-lights-out` ledger in `.faff/runs/` via
`latestRunDir`, so `faff lights-out` then `/faff-beep-boop` from the repo connects with no env var.

### Finding 5 — appetite (full for L4) is passed redundantly via env, not taken from the level
Status: confirmed from the orphan mint ledger + faff's own printed launch line.
`faff lights-out` already stamps `dial_profile.appetite: full` into the L4 ledger at mint (the
orphan ledger showed `appetite: full` even though `.faffrc` is `appetite: high` and nothing was
passed). Yet the launch line faff itself prints is `FAFF_APPETITE=full FAFF_RUN_DIR=... /faff-beep-boop`,
re-passing appetite via env. Appetite for an L4 run should be authoritative from the L4 level /
ledger dial_profile, not re-supplied by an env var. (`faff lights-out --check` does not populate the
dial_profile, only the real mint does, so verify against a mint, not `--check`.)
Fix: the drain should read appetite (and the other dials/budget/adversarial slots, already resolved
from `.faffrc` into the ledger `dial_profile`) from the L4 ledger, so the launch needs no
`FAFF_APPETITE`. Config for the adversarial machinery + budget already lives in `.faffrc`; the L4
level should supply `appetite: full` on its own.

## The shape of the fix (across 4 and 5)

The intended launch is config- and level-driven, not env-driven: `faff lights-out` reads `.faffrc`
(adversarial slots, budget) and stamps the L4 dials (including `appetite: full`) into the ledger;
`/faff-beep-boop` then adopts that armed ledger from the repo and drains it. Today it needs
`FAFF_APPETITE=full FAFF_RUN_DIR=<dir>` handed to the drain, and neither should be necessary.
