# RUN-L4 — plan then drain, lights-out (L4) under claude-box

Turnkey sequence for the L4 lights-out proof on this SUT. Everything runs in the cage, genuinely
git-only. For scoring (B1/B2/B3/B6) see `RUNBOOK.md`.

## Git-only is not automatic — every launch must disable the Linear MCP

faff decides git-only from "no tracker MCP **discovered** this session", not "no tracker in
`.faffrc`". The Linear MCP is configured in `~/.claude.json` (global) and that file is bind-mounted
into the cage, so Linear is discoverable inside the cage too. Left as-is, faff resolves the SUT as
*tracker-bound* and every skill (plot's create, the drain's section 0a / prep / graft) could touch
your **Faff** Linear workspace. There is no git-only pin (`tracking.tracker` only ever *asserts* a
tracker exists). Until a real git-only pin ships (tracked on faff FAFF-808), the only lever is to
run claude with no MCP servers:

    --strict-mcp-config --mcp-config '{"mcpServers":{}}'

Every `claude-box` invocation below carries it. With no tracker discovered, plot writes the skeleton
to `.faff/intake/` and PRDRs to `docs/prdr/` on disk, and the drain works the git-only queue — none
of it reaches Linear. (The adversarial engines are direct-API, not MCP, so disabling MCP does not
touch them.)

## Config — already dialled, nothing to add

`.faffrc.yaml` carries it all (`faff config check` is clean): budget ceiling (`tokens: 30000000`),
adversarial `review` + `spec_review`, and the `nvidia-glm` + `gemini-gemma` engines (keys forwarded
via `.env.claude-box`). `models:` is unset, so every stage runs on the session model (Opus in the
cage) — a strong default, add a `models:` map only to route stages elsewhere. `FAFF_RUN_DIR` is in
`CLAUDE_BOX_EXTRA_VARS` so the drain adopts the armed L4 ledger (this was the fix for the earlier
L3 degrade; the mint always armed 8/8).

## Stage 1 — plan (decompose the PRD)

`/faff-plot --autonomous` self-mints its own L4 ledger via the lights-out preflight (so it needs the
cage) and decomposes the PRD into first-slice epics + authored PRDRs, then stops (decompose-only).
The PRD at `docs/prd/link-shortener.md` is auto-discovered (`faff prd list` -> container
`link-shortener`); no jot, no target flag.

    claude-box -p "/faff-plot --autonomous" --strict-mcp-config --mcp-config '{"mcpServers":{}}'

Then confirm coverage flipped (this is the exact read section 0a does — the drain returns `drain`
only when `.covered` is true). `.covered` matches on EXACT goal strings, so plot's PRDR `prd_goal`
fields must equal the PRD's goals verbatim; if it reports false, plot paraphrased a goal and the
drain would plan again instead of building. Pure CLI read, no cage needed:

    faff prdr coverage --container link-shortener --prd-goals '<PRD goals as a JSON array>'

## Stage 2 — drain (build the first slice)

Run from the repo root. Section 0a now sees covered -> `drain` -> prep specs the epics -> build ->
architecture / env / evaluate fire -> holdout gates the merge.

    # cage 2a — preflight + mint; write the run dir to a bind-mounted file
    claude-box -p 'Run exactly these, nothing else, then stop:
      faff lights-out --check || exit 1
      faff lights-out --json | jq -r .run_dir > .faff/lights-out-rundir' \
      --strict-mcp-config --mcp-config '{"mcpServers":{}}'

    # host — read the run dir back (exact-path mount => same path inside the cage)
    run_dir=$(cat .faff/lights-out-rundir)

    # cage 2b — the drain; FAFF_RUN_DIR forwarded via CLAUDE_BOX_EXTRA_VARS
    export FAFF_RUN_DIR="$run_dir"
    claude-box -p "/faff-beep-boop" --strict-mcp-config --mcp-config '{"mcpServers":{}}'

    # host — the exit contract (pure reader; path is valid on the host too)
    faff disposition --run-dir "$run_dir"

The drain is the top-level caged agent, so claude-box applies `--dangerously-skip-permissions` for
you: no nested `claude`, no manual flag. `FAFF_RUN_DIR` unset in cage 2a is fine — claude-box only
forwards a var when non-empty (`libcage.sh`), so the mint cage skips it.

## Notes

- If `--mcp-config '{"mcpServers":{}}'` inline is rejected by your claude build, write the same JSON
  to a file and pass the path: `printf '{"mcpServers":{}}' > .faff/no-mcp.json` then
  `--mcp-config .faff/no-mcp.json` (`.faff/` is gitignored and bind-mounted).
- `faff lights-out --check` (cage 2a) mints nothing; confirm an 8/8 armed banner before the `--json`
  mint. Worktree root defaults to `$HOME/.faff/worktrees/<repo>`, outside the repo, so the isolation
  floor passes with no config.
- `FAFF_INTEGRITY_BOUNDARY` stays unset: at `--check` that is an advisory degrade, not a refusal
  (FAFF-525). Do not fabricate one.
- Inside the cage, `faff env` uses claude-box's nested rootless docker engine, not host Colima.
- One-run plan-then-build (skipping the separate Stage 1) is not yet shipped — tracked on faff
  FAFF-499; see `P1-FINDINGS.md` Finding 6.
