---
name: aiw-context
description: Record and recall opt-in progressive Change context across sessions and harnesses.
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

## Long-term memory and close

- Run `aiw context promote-candidates` and keep its default-deny bar. Promote only durable, evidence-backed knowledge into configured `docsDirs`.
- Before the control plane removes the Change worktree, run `aiw context check` and archive completed context with `aiw context archive`.
- Use `aiw context recall --archives` to list archives and `aiw context recall --archive <id>` to inspect one without extracting it.
