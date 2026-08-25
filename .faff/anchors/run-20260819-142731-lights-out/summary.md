INSTALL-HEALTH: RESULT: 31 skill(s) missing from /Users/shftwst/.agents/skills, install is not clean. Remediation: run `faff sync` (or `bash scripts/link-skills.sh --global --replace --prune`). Surface-only; not run autonomously.

Methodology: faffter-dark-methodology-agile-delivery

# Beep-Boop Run, 2026-08-25 (L4 lights-out, epoch 15 resume)

Mode: full (git-only, inherited L4 ledger) · Level: L4 (8/8 armed, enforced)
Waves: 0 build (prep-only re-attempt of the parked mint epic) · Sentry: no trips, intervention continue throughout · max intervention: continue
Stop reason: product-incomplete

## Unit economics

Run spend this session 16.0M tokens (transcript), about $15.63 priced from the built-in map. New ships this epoch: 0. Attempts this epoch: 1 (the mint-epic spec-review re-attempt; no build dispatch). Cumulative run remains far under the 300M-token / 30-attempt ceiling, no breach. Cost per shipped and per attempt figures in `faff economics` reflect the cumulative skeleton ship, not new epoch-15 output.

## Headline: the new reviewer pool cleared the transport outage, and the mint epic now gets a genuine founded rejection

The operator's `.faffrc.yaml` edit this morning expanded the adversarial pool to five backends. That fixed the reviewer-transport-outage that parked epochs 8, 11 and 12. This epoch, `studio-qwen` (openai `Qwen3.8-27B-4bit` at `studio.longhair-escalator.ts.net:8001/v1`, chain index 2) served all four spec-review lenses cleanly (fan-out exit 0). So the mint epic gk-20260819-weudrt ("Persistent short-code mint via POST /shorten") re-parked, but for the first reliably-founded reason rather than an infrastructure outage: the adversarial review returned `reject-approach`, a real spec/design verdict that needs a human scope call.

Correction to the prior framing: the epoch-8 record of "founded blockers across all four lenses" was itself a transport-floor artifact (all lenses unavailable), not a real founded verdict. The only genuine prior founded objection was the epoch-6 infosec storage-DoS major, and the rate-limit amendment does resolve it (infosec no longer says "no limiter"). Against the amended spec the reviewers then found five further founded majors, described below.

## Build queue verdicts at admission

- admitted this epoch: 0 (the mint epic parked at the spec-review gate, before build admission)

## Shipped (auto-merged): 0 new this epoch

- gk-20260819-wng8an ("Architecture decision and compose skeleton with health check") remains shipped from epoch 2 (merged `2e1647b`, integrity custody-trusted via FAFF-892). Reconciled again this epoch: pass, in main history, no divergence. Post-merge verification on record: verified-ok (`go test ./...` exit 0 under golang:1.23).

## Parked: 1

- gk-20260819-weudrt ("Persistent short-code mint via POST /shorten"), re-parked at the adversarial spec-review gate. Root cause class: founded-reject-approach (not a transport outage, not a capacity park, not a re-slice-handoff). The spec is unchanged, attached, lights-out admissible (16 born-verifiable scenarios, 20 concrete DONE items, confidence high, build-tier complex), and was reviewed as-is, not re-spec'd.

  Aggregated verdict `reject-approach`, review round 7, artifacts suffixed `e15`. Three of four lenses refuted, each carrying a major; methodology clear; transport floor not triggered (all lenses served):
  - architectural (major): the in-process `RemoteAddr` fixed-window limiter is correct only for a single api instance. The 429 acceptance oracle (`n1 - n0 == 60`) and the spec's own named multi-instance extension point both break at more than one replica; correcting it is a keying-contract rewrite, not an additive change.
  - infosec (major #1): the limiter fails open on an allocation or bookkeeping failure, minting instead of returning 429 on an unspecified error path.
  - infosec (major #2): `RemoteAddr` keying behind a proxy or load balancer pools all clients into one key, causing service-wide 429 and trivial evasion.
  - QA (major #1): the 405 `method_not_allowed` structured-body DONE item has no scenario and contradicts the plain-text 405 that Go `ServeMux` method patterns emit.
  - QA (major #2): the rate-limit scenario is non-deterministic under window alignment (epoch versus first-request) and declares no reset oracle.

  This needs a human scope call, along one of two paths: accept the single-instance limiter as an explicit documented v1 constraint and fix the in-place acceptance gaps in prep, or treat multi-instance correctness as in-scope and re-approach the design. L4 forbids overriding a founded reject or re-speccing the converged spec autonomously. Log: gk-20260819-weudrt/park.md, park-record.json (epoch-15), spec-review round-e15.json and process-summary-e15.txt.

```faff-parks
[{"issue":"gk-20260819-weudrt","root_cause_class":"founded-reject-approach","phase":"spec-review","epoch":15,"review_round":7}]
```

## Blocked (behind the parked mint epic): 3

- gk-20260819-1ckwj6 (GET /{code} redirect + restart persistence), gk-20260819-8td0lv (TTL expiry), gk-20260819-xqkaty (acceptance suite). Linear chain; none reachable until gk-20260819-weudrt promotes and builds.

## Ground-truth divergences: 0 (reconcile pass, L4)

The shipped skeleton reconciled against git ground truth: head sha `2e1647b` is an ancestor of HEAD `129b6f4`, integrity custody-trusted, no phantom-merge. Sibling baseline attested (4 entries; none flipped terminal within the run window). Disposition pass, consistent.

## Per-run holdout (10b)

Not applicable this epoch. No new code merged, so the integrated post-merge system is unchanged from epoch 2 (the skeleton alone), whose acceptance the per-issue code-blind holdout already proved. The full-PRD acceptance suite (PRDR 0003) stays unreachable while the chain is blocked at mint.

## Product-incomplete (holdout / run-done escalation)

`faff run-done` returned escalate, reason product-incomplete, decided by the fixed PRD floor (prd_satisfied false; PRDRs 0001, 0002, 0003 unmet, only the skeleton delivered). The run escalates to needs-human rather than claiming PRD-done. This is the correct L4 terminal state: the sole actionable item parked on a founded reject that a human must resolve.

## Operator follow-ups (surfaced, not auto-actioned)

- Stale reviewer-pin: `spec-review-pin --resolve` still returns a chain led by a stale epoch-6 pin (ollama `qwen3.8:27b-mlx` at `studio:11434`), which is absent from the current pool. The chain fell through to `studio-qwen` at chain index 2 as designed, so it did not block, but the pin should be cleared or re-pinned to `studio-qwen`.
- Spark backend down: `spark-qwen` (`unsloth/Qwen3.8-27B-NVFP4` at `spark.longhair-escalator.ts.net`) refused connections on port 80 (ECONNREFUSED `100.117.130.43:80`). Service down or wrong port; the chain advanced past it.
- Section 0a coverage read: `faff run-start` returned `plan` (coverage-thin) only because the PRD's verbatim goal sentences do not string-match the PRDRs' condensed goal phrasings; with matching phrasings coverage is 5/5 covered. The roadmap is fully sliced, so this epoch correctly drained rather than re-plotting. Worth tightening the goal-string matching or the section 0a goal-extraction so the coverage signal is not phrasing-sensitive.

## Install health

Doctor exit 1 at entry: 31 skills missing from `/Users/shftwst/.agents/skills` (the global skills dir). Surfaced only; `faff sync` was not run autonomously. GitHub auth check: authed (alechill). Neither affected this epoch's work; the run is git-only with no remote.
