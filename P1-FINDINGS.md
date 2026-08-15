# Findings — P1 link-shortener SUT (L4 lights-out exercise)

Source: P1 runbook exercise, 2026-08-15. Destination: FAFF backlog.
These are the first-failure-rung findings from driving an L4-dialled SUT.

## Finding 1 — No autonomous /faff-plot re-entry when spec-review rejects an increment mid-prep

Up-front autonomous decomposition already works: at L4, beep-boop section 0a run-start returns
`plan` on thin PRD coverage and invokes `/faff-plot --autonomous`, which self-mints an L4 ledger
and recurses to first-slice epics plus admitted PRDRs (yagni then admit then accept). The gap is
the reactive path: a spec-review `methodology reject-approach` raised DURING prep has no autonomous
route. faff-prep sends it to a human-interactive `/faff-plot` and states so directly, "no
autonomous plot re-entry seam exists". So a slice that reaches prep still too big parks for a human
rather than being re-sliced autonomously, which contradicts the L4 premise that delivery
methodology (breaking work into releasable iterations) is automated.

Fix: wire faff-prep's L4 `methodology reject-approach` to the same `/faff-plot --autonomous` seam
the run-start `plan` verdict already uses. Keep the human `/faff-plot` park at L1 to L3.

Correction note: an earlier draft of this finding claimed no autonomous plot seam exists at all.
That was wrong. The up-front seam exists; only the reactive-mid-prep one is missing.

## Finding 2 — `multi-lens reject-approach -> plot wins` strands prep-level objections

When a spec-review returns `reject-approach` with several objecting lenses including methodology,
faff-prep routes the whole verdict to plot ("higher altitude wins"). Plot can only address the
scope/methodology objection. The architectural, infosec, and QA objections are prep-level
(revise-in-place) and are carried to plot, which cannot fix them.

Observed on this run: an over-scoped MVP spec drew architectural (CHAR(7) vs TEXT, /healthz
liveness-only vs a readiness check), infosec (open-redirect never named as an accepted limit), and
QA (a non-born-verifiable DoD line) objections alongside the methodology one. All routed to plot.

Fix: split the routing so the methodology/scope objection drives the plot re-slice while the
design-lens objections feed a prep revise loop on the resulting slices (or are re-raised at
re-prep), rather than being discarded at the plot boundary.

## Finding 3 — A born-verifiable-DoD spec still shipped a non-born-verifiable DoD line, caught only by the adversarial QA lens

The spec's DoD included "no timestamp comparison happens in the api": an internal-code-path
prohibition with no HTTP oracle. With api and db clocks aligned in one compose stack, a
`time.Now()`-in-Go build passes every scenario, so nothing exercises the prohibition. Deterministic
`faff dod classify` did not flag it; only the adversarial QA lens did. This dents the P1 operator
premise that the DoD is 100% born-verifiable with zero needs-human punts.

Fix: add a born-verifiability lint to `dod classify` that flags any DoD item which is neither a
Given/When/Then scenario nor a MUST/comparator assertion over an observable, so a non-born-verifiable
criterion is caught deterministically at classify time, not only by an adversarial reviewer that
may or may not be configured.
