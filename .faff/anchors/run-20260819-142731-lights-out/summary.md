Methodology: faffter-dark-methodology-agile-delivery

# Beep-Boop Run — 2026-08-21 (L4 lights-out, epoch 3 resume)

Mode: full (git-only, inherited L4 ledger) · Level: L4 (8/8 armed, enforced)
Waves: 0 build (prep-only re-attempt) · Sentry: continue throughout (no trips) · max intervention: continue
Stop reason: product-incomplete

## Unit economics
Run spend this session ~21.3M tokens (transcript) · ~$19.10 · 0 new ships this epoch · 1 attempt (prep re-attempt, no build dispatch). Cumulative run remains well under the 300M-token / 30-attempt ceiling (no breach).

## Headline — the mint-epic reviewer outage re-parks, now with an exact root cause
This epoch re-attempted the one actionable item: the parked mint epic gk-20260819-weudrt (POST /shorten), whose spec is complete, attached, and lights-out admissible and which parked last epoch only at the adversarial spec-review QA lens on a reviewer-transport-outage. The operator's epoch-2 remedy was to curate a new `adversarial.refs` pool `[studio-qwen, gemini-paid]`. Re-running the QA lens against that pool re-parked on the same class, for a now precisely-located config reason (below). No new epic shipped; the skeleton gk-20260819-wng8an remains the only epic on `main`.

## Build queue verdicts at admission
- admitted this epoch: 0 (the mint epic parked at the prep spec-review gate, before build admission)

## Shipped (auto-merged): 0 new this epoch
- gk-20260819-wng8an ("Architecture decision and compose skeleton with health check") remains shipped from epoch 2 (merged `2e1647b`, integrity custody-trusted via FAFF-892, post-merge verified-ok). Reconciled again this epoch: pass, in-history, no divergence.

## Parked: 1
- gk-20260819-weudrt ("Persistent short-code mint via POST /shorten") — re-parked at the adversarial spec-review QA lens, root cause reviewer-transport-outage. NOT a spec defect and NOT a capacity park: the spec is unchanged and still converged (epoch-2 objections 13→7→2, blocker cleared after round 1; architectural, infosec, and methodology lenses all clear this epoch too). The QA lens could not obtain a founded verdict against the new pool:
  - studio-qwen (`qwen3.8:27b-mlx` at `http://studio.longhair-escalator.ts.net:8001`): HTTP 404 model-not-served, so the chain advances. `:8001` responds but is auth-gated (`GET /v1/models` returns HTTP 401) and does not serve this model. The same model is served keyless at `:11434` (ollama `GET /v1/models` returns HTTP 200 and lists `qwen3.8:27b-mlx`). The `.faffrc.yaml` `studio-qwen` entry carries no `api_key_env` but its active `host:` is now `:8001`, with the `:11434` line commented directly above it. Both `studio-*` entries were switched to `:8001`.
  - gemini flash-lite (`models/gemini-3.5-flash-lite`): serves the other three lenses fine but still produces non-parseable QA output ("no recognised finding section"), exit 10. Unchanged from epoch 2.
  - Chain exhausted, `review-call.mjs` exit 9, aggregate transport floor returns `needs-human` (QA blocker). L4 forbids treating a reviewer outage as approve.
  - Network egress from the review transport is healthy this run (studio host answered 404/401, gemini answered). The blocker is purely which backend the config points the mandatory QA lens at.
  - Log: gk-20260819-weudrt/park.md (epoch-3 section); spec-review round-5.json.

```faff-parks
[{"issue":"gk-20260819-weudrt","root_cause_class":"reviewer-transport-outage","phase":"spec-review","epoch":3}]
```

## Blocked (behind the parked mint epic): 3
- gk-20260819-1ckwj6 (GET /{code} redirect + restart persistence), gk-20260819-8td0lv (TTL expiry), gk-20260819-xqkaty (acceptance suite). Linear chain; none reachable until gk-20260819-weudrt promotes and builds.

## Ground-truth divergences: 0 (reconcile pass, L4)
Shipped skeleton reconciled against git ground truth: head_sha `2e1647b` is in `main` history, integrity custody-trusted, no phantom-merge. Sibling baseline attested (4 entries, none flipped terminal within the run window). Post-merge verification: verified-ok, no regression.

## Per-run holdout (10b)
n/a this epoch. No new code merged, so the integrated post-merge system is unchanged from epoch 2 (the skeleton alone), whose acceptance the per-issue code-blind holdout already proved (meets-spec, 7/7). The full-PRD acceptance suite (Project 3) stays unreachable while the chain is blocked at mint.

## Product-incomplete (L4 escalation) — needs human
`faff run-done` verdict: escalate / product-incomplete (floor: prd_satisfied=false). The PRD's core outcome (mint a code, redirect it, honour a TTL, prove it end to end) is not delivered: only 1 of 5 epics is on `main` (the skeleton). The 3 covering PRDRs (0001 core shorten-and-redirect, 0002 TTL, 0003 acceptance) are all Accepted but unmet. The chain is blocked at epic 2 (mint) by the adversarial spec-review QA-lens backend gap, not by any product or spec defect.

Operator fix (a config decision, not taken autonomously in an L4 run; intent is genuinely ambiguous because `:8001` was chosen deliberately for both studio entries yet is auth-gated and does not serve the model). One of:
1. Point `studio-qwen.host` back to `http://studio.longhair-escalator.ts.net:11434` (keyless ollama, model confirmed served).
2. Add the `:8001` server's `api_key_env` to the `studio-qwen` backend and confirm `:8001` actually serves `qwen3.8:27b-mlx` (currently 404).
3. Add any other parseable-QA-capable backend to `adversarial.refs` (for example a hosted OpenRouter/NVIDIA model with quota).

After the fix, re-run the drain: the mint spec is already attached and admissible; a completed QA lens approves, promotes, and graft builds it on the already-merged skeleton, and the chain (redirect, TTL, acceptance) flows.

## Secondary findings for the operator
- The QA lens is the sole hard blocker. The other three lenses (architectural, infosec, methodology) pass cleanly on gemini flash-lite; only the QA refute prompt needs a backend that returns the required `### <severity>:` finding format. flash-lite does not, on either epoch.
- The reliability theme is unchanged from prior drains: the adversarial review backend pool is the recurring blocking item. The fastest unblock is option 1 above (a one-line host revert to the confirmed-serving keyless `:11434` endpoint).

## Discovered scope (execution-reported): 0 new this epoch
No builds ran, so no new discovered scope. The two hardening items surfaced in epoch 2 (db retry/isTransient unit tests; startup retry config hardening) remain surfaced-not-filed for operator/next-run triage.

## Prep queue summary
- Promoted/shipped: 0
- Parked: 1 (mint epic, reviewer-transport-outage, epoch 3)

## Tidy findings
Git-only greenfield: single canonical spec set, no tracker backlog to groom (noop by inspection).

## Notes
- runcheck: clean (admitted 1, terminal outcome recorded). Reconcile (11.5): pass. Events chain intact across the epoch-3 resume (owner re-stamped running at 10:08; heartbeat refreshed; sentry poller respawned; no sentry trips).
- The one substantive change this epoch versus epoch 2: the reviewer outage is now diagnosed to an exact, one-line-fixable config cause (studio-qwen host `:8001` vs the confirmed-serving keyless `:11434`), rather than a diffuse rate-limit/quota exhaustion.
