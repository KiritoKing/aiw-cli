---
name: aiw-context
description: Record, recall and hand off an active AIW Change across sessions or harnesses. Export a read-only Markdown or JSON summary when Change Context is enabled.
---

<!-- AIW-GO-WORKTREE-V1 -->

# AIW Change Context

This skill applies when the current Agent Repo enables `context.enabled: true` in `aiw.yaml`.

## Session start

- Read `.aiw/context/index.md` for the L0 route card. If it is absent, run `aiw context init`.
- Recall only the relevant slices with `aiw context recall --repo`, `--topic`, `--decisions`, `--requirements`, or `--query`.
- Use `aiw context brief --live` when current business worktree branches and Git state matter.

## Record meaningful changes

- Record requirement status, external assets, decisions, blockers, and repository implementation or verification milestones with `aiw context record`.
- Record decisions with sources and rationale. Use `--supersedes` when replacing an earlier decision.
- Use `aiw context record topic` for substantial free-form analysis, then keep the L0 index concise.
- Never record credentials, cookies, tokens, or other secrets. The CLI rejects common credential patterns.

## Hand off an active Change

- Record acceptance criteria in requirement details, repository progress in summaries, and verification results as report, pipeline or mr assets. Keep pending decisions and actions in open items. Give each action an owner where known.
- Run `aiw context handoff` for Markdown or add `--json` for structured output. Use `--next "Check the retry case"` for an export-only suggestion. Add `--live` on the matching Change branch for readiness and dirty counts. Readiness describes setup, not acceptance.
- Review the text for the intended audience. The command writes to stdout only. Sharing, dispatch and session ownership stay with the caller.
- On receipt, verify the current branch, permissions and worktree status. Resolve IDs with `aiw context recall --requirements --open-items --decisions active` or `--kind report,pipeline,mr`. For older clients without `handoff`, combine `aiw context brief --live` with those queries.

## Long-term memory and close

- Before archiving a single completed session in any harness while the Change remains active, use `aiw-archive-session` to distill ADR decisions and milestones into `.aiw/context/`, verify with `aiw context check`, and soft-archive that session via the harness. Do not run `aiw context archive` for single-session cleanup.
- Run `aiw context promote-candidates` and keep its default-deny bar. Promote only durable, evidence-backed knowledge into configured `docsDirs`.
- Before the control plane removes the Change worktree, run `aiw context check` and archive completed context with `aiw context archive`.
- Use `aiw context recall --archives` to list archives and `aiw context recall --archive <id>` to inspect one without extracting it.
