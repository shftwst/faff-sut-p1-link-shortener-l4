# RUN-L4 — one-run plan-then-build, lights-out (L4) under claude-box

Turnkey sequence for the L4 lights-out proof on this SUT. Everything runs in the cage, genuinely
git-only. Since FAFF-499 shipped, decompose and build happen in a single arm cycle: `/faff:faff-beep-boop`
plots the PRD and then falls through to the build lanes in the same run. There is no separate plan
stage any more. For scoring (B1/B2/B3/B6) see `RUNBOOK.md`.

## Git-only via the tracker pin (FAFF-808)

`.faffrc.yaml` sets `tracking.tracker: none`, the reserved git-only sentinel. Every skill resolves
git-only from that pin before it attempts any MCP discovery, and a skill that reads `git-only` must
not upgrade to tracker-mode even when the Linear MCP is visible in the cage (`tracker.js`, FAFF-808).
Confirm it with a pure read, no cage needed:

    faff tracker probe            # prints: git-only

This replaces the old `--strict-mcp-config --mcp-config '{"mcpServers":{}}'` lever. The Linear MCP is
still bind-mounted into the cage via `~/.claude.json`, but the pin keeps plot, prep, and graft on the
git-only queue regardless, so nothing reaches your Faff Linear workspace. plot writes the skeleton to
`.faff/intake/` and PRDRs to `docs/prdr/` on disk; the drain works the git-only queue. (The
adversarial engines are direct-API, not MCP, so they are unaffected either way.)

## Config — already dialled, nothing to add

`.faffrc.yaml` carries it all (`faff config check` is clean): the git-only pin above, budget ceiling
(`tokens: 30000000`), adversarial `review` + `spec_review`, and the `nvidia-glm` + `gemini-gemma`
engines (keys forwarded via `.env.claude-box`). `models:` is unset, so every stage runs on the
session model (Opus in the cage), a strong default; add a `models:` map only to route stages
elsewhere. `FAFF_RUN_DIR` is in `CLAUDE_BOX_EXTRA_VARS` so the drain adopts the armed L4 ledger (the
fix for the earlier L3 degrade; the mint always armed 8/8). `FAFF_RUN_HEARTBEAT_STALE_SECS=7200` is
forwarded too: a long plot/prep producer subagent does not tick the parent run heartbeat, so under
the larger adversarial deadlines (`adversarial.timeout: 600`, multi-round via the convergence yield)
a healthy producer can age the heartbeat past the 900s default and trip a false-positive sentry
abort (the open half of P1-RUN-FINDINGS Finding 7). The 2h window clears the worst producer runtime;
the token ceiling remains the runaway backstop.

## The run — preflight, mint, drain

Run from the repo root. `faff lights-out` mints the armed L4 ledger and prints the run dir; the drain
adopts it via `FAFF_RUN_DIR`. Inside the drain, section 0a reads coverage: on this greenfield PRD it
is thin, so run-start returns `plan`, `/faff:faff-plot --autonomous` decomposes the PRD into
first-slice epics and authored PRDRs, and the run falls through to prep -> build in the same pass (FAFF-499, L4
unconditional). Architecture / env / evaluate fire, and the holdout gates the merge.

    # cage 1 — preflight + mint; write the run dir to a bind-mounted file.
    # `env -u FAFF_RUN_DIR` strips any stale value a prior run left exported in the
    # shell: cage 1 must mint with FAFF_RUN_DIR unset. A leftover value pointing at a
    # gone run dir makes `faff budget check` resolve a named-but-absent ledger, which
    # flips the budget guardrail to reachable:absent and REFUSES the whole preflight.
    env -u FAFF_RUN_DIR claude-box -p 'Run exactly these, nothing else, then stop:
      faff lights-out --check || exit 1
      faff lights-out --json | jq -r .run_dir > .faff/lights-out-rundir'

    # host — read the run dir back (exact-path mount => same path inside the cage)
    run_dir=$(cat .faff/lights-out-rundir)

    # cage 2 — the drain; FAFF_RUN_DIR forwarded via CLAUDE_BOX_EXTRA_VARS
    export FAFF_RUN_DIR="$run_dir"
    claude-box --model claude-opus-4-8 --effort high --verbose --output-format stream-json -p "/faff:faff-beep-boop" | tee run.log

    # host — the exit contract (pure reader; path is valid on the host too)
    faff disposition --run-dir "$run_dir"

The PRD at `docs/prd/link-shortener.md` is auto-discovered (`faff prd list` -> container
`link-shortener`); no jot, no target flag. The drain is the top-level caged agent, so claude-box
applies `--dangerously-skip-permissions` for you: no nested `claude`, no manual flag. Cage 1 must
mint with `FAFF_RUN_DIR` unset; claude-box forwards it only when non-empty (`libcage.sh`), so an
empty shell var is skipped, but a value a prior run left exported IS forwarded and refuses the mint
on the budget guardrail. The `env -u FAFF_RUN_DIR` on the cage-1 line above makes this
unconditional regardless of shell state.

Optional coverage read, once the run has been through section 0a's plot pass, to confirm the PRDRs
cite every PRD goal verbatim (`.covered` matches on exact goal strings; a paraphrased `prd_goal`
reports false). Pure CLI, no cage:

    faff prdr coverage --container link-shortener --prd-goals '<PRD goals as a JSON array>'

## Notes

- `faff disposition --run-dir "$run_dir"` reads the ledger the drain adopted. If section 0a's plan
  branch mints a distinct build run dir under `.faff/runs/`, read the newest one instead.
- `faff lights-out --check` (cage 1) mints nothing; confirm an 8/8 armed banner before the `--json`
  mint. Worktree root defaults to `$HOME/.faff/worktrees/<repo>`, outside the repo, so the isolation
  floor passes with no config.
- `FAFF_INTEGRITY_BOUNDARY` stays unset: at `--check` that is an advisory degrade, not a refusal
  (FAFF-525). Do not fabricate one.
- Inside the cage, `faff env` uses claude-box's nested rootless docker engine, not host Colima.
- `slots.transport` is intentionally unset: the default occupant `faffter-noon-transport-private-network`
  is zero-config and resolves the evaluator's base host from the runtime provision context. Under the
  cage's nested rootless docker the topology is `dind-in-cage`, so it rebases onto a shared
  user-defined docker network (not host-gateway, which does not route under rootless) and tears it
  down itself. `lights-out --check` does not gate on transport; this is not a gap.
