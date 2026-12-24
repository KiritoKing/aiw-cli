---
name: aiw
description: Initialize, lint, materialize, inspect, and close AIW Agent Repo changes; manage optional Change Context across sessions.
---

<!-- AIW-GO-WORKTREE-V1 -->

# AIW

The control plane owns Agent Repo worktrees and sessions. AIW owns its business worktrees and `repos/` links.

- Check `aiw --help`, `aiw doctor --json` and `aiw lint --json` for local prerequisites and issues.
- For initialization, registration, version locking, or skill setup, read [init.md](references/init.md).
- For Change selection, materialization, readiness, repair, workspace sync, or close, read [reference.md](references/reference.md).
- When `context.enabled: true` in `aiw.yaml`, read [context.md](references/context.md) for session start, record, recall, handoff and Change archive. For single-session soft archive with Context enabled, read [archive-session.md](references/archive-session.md).
- Dispatch business work only after materialization reports ready. Verify Git status, diff and delivery in every selected repo separately.
- Before close, verify worktree safety and archive enabled context. The control plane removes the root only after close succeeds.
- Keep credentials outside project context. `aiw lint --fix` affects only the AIW-managed AGENTS block; other findings require review.
- Use `sync-ai-context rules generate/check --source ... --profile ... -o ...` for migrated global rules. Old `aiw rules` remains compatible during migration; use one writer per snapshot.
