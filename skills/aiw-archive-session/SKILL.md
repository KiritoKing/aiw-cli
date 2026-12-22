---
name: aiw-archive-session
description: Distill ADR decisions and key milestones from an agent session into AIW Change Context (.aiw/context/), verify context integrity, and archive the session on any harness that supports session archiving.
---

<!-- AIW-GO-WORKTREE-V1 -->

# AIW Archive Session

Use this skill when closing out a conversation or worker session inside an AIW Agent Repo with `context.enabled: true` so architectural decisions (ADRs) and delivery milestones are preserved in `.aiw/context/` before the session is archived in the active harness.

## Scope and boundary

- **Session archive (this skill)**: Record durable decisions and milestones from one session into the active `.aiw/context/`, then soft-archive that session in its harness. The Change stays active; do **not** run `aiw context archive`, do **not** run `aiw change close`, and do **not** delete branches, worktrees, or session transcripts.
- **Change close archive (`aiw context archive`)**: Freezes the entire Change context into an immutable ZIP right before the control plane deletes the root Change worktree (see `aiw-context`).
- **Harness-agnostic**: Works with any harness that exposes a reversible session-archiving API/tool/CLI. Never fabricate tools and never fall back to permanent deletion (`delete`) when archiving is unavailable.

## Workflow

### 1. Verify Change Context and target session

1. Confirm `context.enabled: true` in `aiw.yaml` and locate the Change worktree root.
   - If Change context is disabled, stop and inform the user to opt in with `aiw context enable`; do not archive the session before context is persisted.
   - If `.aiw/context/index.md` does not exist yet, initialize it with `aiw context init`.
2. Identify the target session explicitly: the current session (`self`) or a named/identified sibling/worker session. Never guess a session ID or archive an unrelated active session.
3. Read the L0 brief and existing active decisions to avoid duplicate IDs and to detect superseded decisions:
   ```bash
   aiw context brief
   aiw context recall --decisions active --open-items active --json
   ```

### 2. Distill ADR decisions and key milestones

Extract only verified, decision-grade facts from the session—skip chatter, raw logs, and speculative drafts.

- **ADR decisions (primary)**: For every confirmed architectural, protocol, schema, ownership, or workflow decision, record it with `aiw context record decision`:
  ```bash
  aiw context record decision \
    --id dec-YYYYMMDD-short-slug \
    --title "Concise decision title" \
    --decision "What was decided and where it applies" \
    --rationale "Why this option was chosen and key constraints" \
    --scope "repo_a,repo_b" \
    --durability change_only \
    --source-url "https://..." \
    --actor "<actor>" \
    --harness "<harness>"
  ```
  - Match the existing decision ID convention in `.aiw/context/` if one is already established.
  - Set `--supersedes <old-id>` when replacing an earlier active decision.
  - Use `--durability long_term` only for durable cross-Change rules backed by verified evidence; otherwise use `change_only`.
- **Supporting milestones (record only what actually changed in this session)**:
  - Business repo commits, pushes, MRs, or verification state → `aiw context record repo`
  - New, updated, or resolved blockers/follow-ups → `aiw context record open-item`
  - Requirement status shifts → `aiw context record requirement`
  - Newly discovered specs, PRs, docs, or dashboards → `aiw context record asset`
  - Substantial free-form analysis that would bloat L0 → `aiw context record topic`
  - If the session concluded with no new ADR (e.g. pure verification or investigation), record a concise closing note with `aiw context record note --ref session-archive --summary "..."` so the closeout remains auditable.
- **Security bar**: Never write secrets, tokens, cookies, credentials, or raw private payloads. `aiw context` rejects common credential patterns, but scrub before writing.

### 3. Verify integrity before archiving (hard gate)

Run a full check and read back the recorded entries:

```bash
aiw context check --json
aiw context recall --decisions active --history --limit 5 --json
```

- **Hard gate**: If `aiw context check` fails (for example, L0 budget exceeded or credential pattern detected), fix the context first (tighten summaries or move long prose to a topic) and re-run until `status` is `passed` (or only non-blocking warnings remain). **Never archive the session while persistence or verification is failing.**

### 4. Archive the session on the active harness

Detect the available reversible archive capability in the current harness and follow its lifecycle contract:

| Harness | Discovery / Target ID | Reversible Archive Action | Self-archive Behavior |
| --- | --- | --- | --- |
| **Paseo** | MCP `list_agents` (filter by `cwd` / `workspaceId`) or `paseo ls` to confirm `agentId` | MCP `archive_agent({ agentId })` or CLI `paseo archive <agentId>` | **Interrupts immediately if running.** Complete all other work, verification, and user-facing summary before invoking self-archive as the final call. |
| **Antigravity** | `$ANTIGRAVITY_CONVERSATION_ID` or `ConversationService/ListConversations` | `POST http://$ANTIGRAVITY_LS_ADDRESS/product.v1.ConversationService/UpdateConversation` with `{"conversationId":"<id>","annotations":{"archived":true}}` | **Non-interrupting soft archive.** Read back via `GetConversation` (`annotations.archived === true`) and report completion. Never call `DeleteConversation`. |
| **Other harness with archive support** | Inspect that harness's documented session/thread list tool, MCP, or CLI | Invoke its documented reversible `archive` operation on the verified session ID | Check whether archiving a running session aborts the current turn; if yes or unknown, treat as interrupting. |
| **No programmatic archive capability** | No archive tool/CLI/API available, or target ID/permission cannot be confirmed | **Do not delete or guess.** Keep the verified `.aiw/context/` updates intact and report what was recorded so the user can archive the session in the UI. | Safe fallback only. |

### 5. Closeout and readback

- **Archiving another session**: Confirm the target session is idle/completed (or the user explicitly authorized interrupting it), invoke archive, read back the harness status to confirm it is archived, and report:
  1. Recorded ADR decision IDs and other context slices updated;
  2. `aiw context check` result (bytes / tokens / status);
  3. Target harness, session ID, and verified archive state.
- **Archiving the current session (`self`)**:
  - For non-interrupting harnesses: archive, verify `archived: true`, then emit the closeout summary.
  - For interrupting harnesses (e.g. Paseo `archive_agent`): ensure every repository change, test, PR/URL, and `.aiw/context/` write + `aiw context check` is finished first. Emit the closeout summary (including recorded decision IDs and check result) before or alongside the final `archive_agent` call so nothing is lost when the harness terminates the turn.
