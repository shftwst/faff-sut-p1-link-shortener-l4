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

## Environment note

The cage session model was `claude-sonnet-5`, not Opus as `RUN-L4.md` assumes ("every stage runs on
the session model, Opus in the cage"). Findings 1 and 2 both turn on judgement calls the drain made
under load (ending the turn to "wait"; fanning four lenses at once at a rate-limited backend), so the
model actually in the cage is worth pinning before drawing conclusions about autonomous posture. The
1M context window was nowhere near full at the stop, so context exhaustion was not a factor.
