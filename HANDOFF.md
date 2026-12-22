# AIW Handoff

2026-12-22 · 原生内置 `aiw-archive-session` Skill（ADR 沉淀至 Change Context + 通用 Harness 会话软归档）

## 已实现

- **新增原生内置 Skill `aiw-archive-session`**（`skills/aiw-archive-session/SKILL.md` 与 `agents/openai.yaml`，含 `<!-- AIW-GO-WORKTREE-V1 -->` 兼容标记）：
  - 定义五步单会话归档闭环：确认 Change Context 与目标会话 → 蒸馏 ADR 决策（`aiw context record decision`）及必要交付/待办里程碑 → `aiw context check --json` 强门禁与读回核验 → 在任意具备可恢复会话归档能力的 Harness（Paseo、Antigravity 及其他支持 `archive` 的控制面）上执行软归档，不支持时安全降级且严禁降级为永久删除 → 区分他归档与中断型/非中断型自归档收尾纪律。
  - 明确划清与 Change 级 `aiw context archive` / `aiw change close` 的边界。
  - 设计记录见 [`docs/2026-12-22-archive-session-skill.md`](docs/2026-12-22-archive-session-skill.md)。
- **嵌入式分发、托管规则与体检集成**：
  - `skills/embed.go` 嵌入 `aiw-archive-session`；`internal/aiw/skill_install.go` 在 `aiw init --with-context` 与 `aiw context enable` 中随 `aiw-context` 一并安装（支持社区 `npx skills add` 与离线 Go 内置兜底，升级 `matchesBundledSkill` 按整目录文件校验幂等性，支持存量仓幂等补装并保留冲突文件保护）。
  - `internal/aiw/agent_context.go` 在开启 Context 时的 `AGENTS.md` 托管块追加单行 `aiw-archive-session` 协作引导。
  - `internal/aiw/doctor.go` 新增 `context-archive-session-skill` 检查项（存在报 `pass`，存量旧仓缺失报 `warn` 且不阻断 `doctor`）。
- **测试与文档同步**：
  - 扩展 `internal/aiw/change_context_test.go` 覆盖默认 `init` 隔离、opt-in 安装、存量仓补装、冲突保护、离线兜底与 `doctor` `warn`/`pass` 行为。
  - 同步更新 `skills/aiw-{context,init,reference}/SKILL.md`、`README.md`、`llms.txt`、`docs/README.md`、`docs/development.md`、`docs/guides/{ai-integration,agent-repo,quickstart}.md`、`docs/reference/cli.md`。

## 已验证

- 基于 `origin/master`（`1dd88aa`）隔离工作树执行全量验收：
  - `go test ./...` 全部通过（`internal/aiw` 86.1s，含新增 `aiw-archive-session` 安装、存量补装、冲突保护、离线兜底与 `doctor` `warn`/`pass` 测试）；
  - `go vet ./...` 通过；
  - `AIW_VERSION=v0.0.0-test scripts/build-release.sh` 四平台二进制（`darwin-arm64`、`darwin-amd64`、`linux-arm64`、`linux-amd64`）构建通过并已清理 `dist/`；
  - `node --test npm/aiw/test/*.test.mjs` 9/9 通过；
  - 15 篇文档共 95 条相对链接校验 0 断链，`git diff --check` 无异常。

## 后续与未验证项

- 尚待合并 PR 后在社区 `npx skills add KiritoKing/aiw-cli --skill aiw-archive-session` 远端拉取链路中做实网验证（PR 合并前离线/兜底回退到内置副本已由单测覆盖）。
- `@chlrc/aiw` npm 发布与新版本 tag 仍按前序 `v0.4.0` 规划推进。
