# Review-backend evaluation — local models as the L4 spec-review reviewer

Date: 2026-08-19. Context: the third L4 drain parked at the adversarial spec-review gate, and the
review had run entirely on `gemini-3.5-flash-lite` (the weakest paid fallback) because the intended
local primary never served (see `P1-RUN-FINDINGS.md` Findings 2, 9, 10). After establishing that the
reviewer prompt was 86% faff `SKILL.md` (261 KB of irrelevant gateway manual) and that removing it is
the real fix, we benchmarked the two studio-hosted local models as candidate reviewers on the trimmed
prompt.

## Method

Identical request for both models, replaying the real spec-review call with the faff `SKILL.md`
dropped from context:

- **Prompt** (~8K tokens): the lens refutation brief (`--system refute-<lens>.md`) + PRD + PRDR + the
  spec under review (`.faff/specs/gk-20260819-wng8an.md`). No faff `SKILL.md`.
- **Lenses**: all four — architectural, infosec, methodology, QA.
- **Transport**: direct `POST /api/chat` to the studio ollama host, `stream:false`, `think:false`,
  non-streaming (review-call.mjs's streaming path idle-times-out against this MLX server — a separate
  bug, Finding 10). One lens at a time, sequential.
- **Cost columns** use the reference rates $0.448 / $1.408 / $0.0832 per Mtok (input / output /
  cache-read); they are what an equivalent hosted call would cost, the local calls are free.

## Timing and throughput

### north-mini-code-1.0:mlx-mxfp8

| Lens | elapsed | input tok | output tok | prompt-eval | gen speed |
|------|--------:|----------:|-----------:|------------:|----------:|
| architectural | 84s | 7,725 | 1,344 | 24.3s (317 tok/s) | 34.6 tok/s |
| infosec | 112s | 7,763 | 3,015 | 23.7s (327 tok/s) | 34.3 tok/s |
| methodology | 45s | 7,735 | 725 | 24.1s (320 tok/s) | 34.5 tok/s |
| QA | 56s | 7,719 | 1,109 | 24.0s (321 tok/s) | 34.5 tok/s |
| **panel** | **297s** | 30,942 | 6,193 | ~24s/lens (~320 tok/s) | ~34.5 tok/s |

Panel cost (hosted-equivalent): cold $0.0226, cached $0.0113.

### qwen3.8:27b-mlx

| Lens | elapsed | input tok | output tok | prompt-eval | gen speed |
|------|--------:|----------:|-----------:|------------:|----------:|
| architectural | 71s | 8,276 | 938 | 0.7s (cache hit)* | 13.4 tok/s |
| infosec | 175s | 8,314 | 608 | 127.5s (65 tok/s) | 12.9 tok/s |
| methodology | 164s | 8,286 | 482 | 127.1s (65 tok/s) | 13.3 tok/s |
| QA | 201s | 8,266 | 976 | 127.3s (64 tok/s) | 13.2 tok/s |
| **panel** | **611s** | 33,142 | 3,004 | ~127s/lens (~65 tok/s) | ~13.2 tok/s |

Panel cost (hosted-equivalent): cold $0.0191, cached $0.0070.

\* The architectural lens hit ollama's prompt cache from an earlier identical probe; qwen's true
cold prompt-eval is ~127s (the other three lenses). A fresh architectural lens would be ~197s, so
qwen's real panel time is closer to ~740s.

### Head to head

- **Prompt-eval**: north-mini ~320 tok/s vs qwen ~65 tok/s — **~5x faster**. On an 8K-token prompt
  that is ~24s vs ~127s per lens; the entire latency gap is prompt-eval, not generation.
- **Generation**: north-mini ~34.5 tok/s vs qwen ~13.2 tok/s — **~2.6x faster**.
- **Panel wall-clock**: north-mini 297s (~5 min) vs qwen 611s+ (~10-12 min).
- Both are cheap at hosted-equivalent rates (~$0.02 cold per panel); locally they are free.
- qwen emitted about half the output tokens (3,004 vs 6,193) — it is terser and raises fewer, more
  targeted objections.

## Quality

Same spec, same lenses. The severity each model assigned is the decisive difference.

| Lens | north-mini | qwen 27B |
|------|-----------|----------|
| architectural | **critical** — persistence never exercised (migrations run, nothing stored) | **major** — health-gate (`service_healthy`) vs the mandated retry-backoff is self-contradictory |
| infosec | **critical** — compose secret leakage (hedged, "typical patterns *may*…") | **major** — fail-open health probe / unverified datastore TLS identity |
| methodology | **critical** — spec preempts the architecture step (hardcodes Go 1.23/PG16) | **minor** — persistence smoke-test gap; explicitly notes the slice is "correct for right-sizing" |
| QA | **critical** — no automated `/healthz` test scenario | **critical** — `"exactly {status:ok}"` is ambiguous (byte-for-byte vs semantic JSON) → untestable |
| **severity spread** | **4x critical** | major / major / minor / critical |

Both produce **relevant, spec-grounded** objections — a night-and-day improvement over the
`SKILL.md`-polluted runs (north-mini had previously refuted faff's own onboarding text) and over
flash-lite (which hallucinated a "DSN -> LFI/RCE" critical). But:

- **Calibration**: qwen returns a real severity range and even *downgrades* a concern to minor and
  affirms the slice is right-sized. north-mini stamps **everything critical**. Under the gate's
  majority/severity roll-up, an all-critical panel forces `reject-approach` every round — the loop-cap
  park — regardless of spec quality. A reviewer that cannot say "this is fine, minor at most" cannot
  let a spec through.
- **Precision**: qwen's objections are sharper — a concrete internal contradiction (health-gate vs
  retry) and a genuine testability trap (the meaning of "exactly"). north-mini's are real but more
  generic.
- **Depth**: north-mini's architectural catch (persistence not actually exercised) was the single
  best finding across all models, so the smaller model is not simply weaker; it is less *calibrated*.

## Verdict

- **qwen3.8:27b-mlx is the better reviewer** for the gate: proper severity calibration and sharper
  findings, at ~2x the latency (still only ~3 min/lens). For a gate whose job is to eventually *pass*
  a spec, calibration outweighs speed.
- **north-mini is a legitimate, ~2x-faster, cheaper reviewer** but its blanket-critical calibration
  makes it unsafe as the *sole* L4 gatekeeper — it would park every run. Usable as a fast fallback or
  a first-pass filter, not the final authority.
- **Prerequisite for either**: the `SKILL.md`-context removal (Finding 10). Without it neither model
  is usable — qwen times out, north-mini gets polluted, smaller-context models truncate.
- **Cross-round stability** (Finding 11): whichever is chosen must serve *every round* of a revise
  loop, not flap to a fallback mid-loop, or the convergence signal breaks. The MLX models'
  unpredictable prompt-eval time is a liveness risk here; a reliable hosted primary avoids it.

## Caveats

- Single-model panels — no cross-lens diversity was tested here; the faff design's adversarial value
  is builder-vs-reviewer, so a single strong reviewer is on-design, but a stuck reviewer has no
  second opinion within a round.
- We only observed both models **reject** a spec that genuinely has defects. Neither was tested
  against a spec that *should pass*; a reviewer must be able to return "no objection" (qwen's earlier
  trimmed architectural probe did return a clean pass, north-mini has not been seen to).
- MLX streaming is broken for this server (idle-times-out); these numbers are all non-streaming. Any
  production wiring to a studio model must route non-streaming.
- qwen's architectural prompt-eval was a cache hit; its true panel time is ~740s, widening the latency
  gap versus north-mini.

## OMLX server (`:8001/v1`) three-way: Ornith / gemma-4-31B-it / Devstral (2026-08-23)

Ran the portable `review-bench` kit against three more studio OMLX models on the OpenAI-compatible
`:8001/v1` server: a **4-lens spec-review panel** (architectural / infosec / methodology / QA) over the
real amended mint spec (`gk-20260819-weudrt`, ~16.5K-token prompts), streaming, `reasoning off`, cold.
qwen3.8-27B-4bit (validated earlier) is the baseline. tok/s are TTFT-derived (time to first *content*
token; the `:8001` server flushes an early SSE frame, so first-byte is misleading).

| model | panel wall-clock | usable lenses | calibration | prefill / gen tok/s |
|---|--:|:--:|---|--:|
| qwen3.8-27B-4bit (baseline) | ~20 min | 4/4 | good — major/minor/obs, ~1 critical | 64 / 13 |
| Ornith-1.5-35B-A3B-MLX-4bit | **260.8s (~4.3 min)** | 4/4 | **hot — 6 criticals across 4 lenses** | **395 / 55** |
| gemma-4-31B-it-MLX-4bit | 1798.4s (~30 min) | 3/4 | **best — 1 critical, clean spread** | 45 / 8.7 |
| Devstral-Small-2-24B-Instruct-2512-4bit | 1070s (~18 min) | 3/4 (1 EMPTY) | erratic | 70* / 13 |

\* Devstral's whole-panel prefill average reads higher (~508) because the empty architectural lens
fast-failed; the substantive lenses ran at ~70 tok/s prefill.

### Per-model verdict as an L4 reviewer

- **Ornith-1.5-35B-A3B — fastest by far, but over-severe.** The MoE (3B active) is the throughput
  standout: the full 4-lens panel in **4.3 min** vs 20-30 for the dense models, ~55 tok/s generation. All
  four lenses parseable. But it stamped **6 criticals across 4 lenses** (architectural critical,critical,
  major,minor; infosec critical,…; methodology critical; QA critical,critical,…) — the blanket-critical
  pattern (cf. north-mini): a reviewer this severe reject-approaches every round and parks every spec.
  Usable as a fast first-pass filter or fallback, **not** the sole gatekeeper — it can't say "this is
  fine." (QA also hit the 2000-token cap.)
- **gemma-4-31B-it — best calibrated, but slow.** Only 1 critical, a clean major/minor/observation spread
  (matches or beats qwen), methodology cleanly passed. But it is the **slowest** — a ~30-min panel at
  ~9 tok/s generation and ~45 tok/s prefill. Quality yes, throughput no; it would benefit most from the
  Phase-0 shared-prefix cache fix, being prefill-bound.
- **Devstral-Small-2-24B — avoid.** A Mistral coding/agentic model; erratic as a reviewer.
  **Architectural returned EMPTY** (out=0), while **infosec and QA ran away emitting 20+ `observation`
  findings each and hit the 2000-token cap** (truncated, never finished). Decent raw prefill but the
  output is unusable — an empty lens plus observation-spam.

### Bottom line

**qwen3.8-27B remains the balanced pick** for the mandatory L4 reviewer (parseable + calibrated +
moderate speed). Of the three tested here: **gemma-4-31B-it** is the quality alternative if ~30-min panels
are acceptable; **Ornith** is a speed play for a fast first pass but needs calibration guardrails;
**Devstral** is not a reviewer. All runs saved under `review-bench/results/CMP-<model>/`.
