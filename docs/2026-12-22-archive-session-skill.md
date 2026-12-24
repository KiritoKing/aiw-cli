# 原生内置 `aiw-archive-session` Skill（沉淀 ADR 至 Change Context 并归档 Harness 会话）

## 现状与目标

开启 `context.enabled: true` 的 Agent Repo 在多会话、多 Harness 协作推进一个 Change 时，高频出现「先把会话中确认的 ADR 决策与关键交付证据沉淀到 `.aiw/context/`，再归档当前或已完成的会话」的操作。此前：

- AIW 仅随 Change Context 分发 `aiw-context` Skill，未覆盖单会话收尾时的「蒸馏 ADR → `aiw context check` 门禁 → Harness 会话软归档」闭环；
- 用户或 Agent 容易混淆「单会话归档」与整份 Change 结束时的「`aiw context archive`（冻结不可变 ZIP）」；
- 在会立即中断运行回合的 Harness（如 Paseo `archive_agent`）中，若未先完成落盘、核验与总结就自归档，会丢失上下文或输出。

目标是在保持 AIW「不直接接管具体控制面/Harness 会话 API」的产品边界下，将 `aiw-archive-session` 作为 opt-in Change Context 配套内置 Skill 原生纳入 AIW 分发、协作规则与 `doctor` 体检，面向任意具备会话归档能力的 Harness 提供统一协议与安全降级。

## 影响范围与设计

1. **新增内置 Skill（`skills/aiw-archive-session/`）**：
   - 新增 `skills/aiw-archive-session/SKILL.md`（含 `<!-- AIW-GO-WORKTREE-V1 -->` 兼容标记）与 `agents/openai.yaml`。
   - 定义五步闭环：确认上下文与目标会话 → 蒸馏 ADR（`aiw context record decision`）及必要里程碑 → `aiw context check --json` 强门禁与读回核验 → 按当前 Harness 能力执行可恢复软归档（覆盖 Paseo、Antigravity 及其他支持归档的 Harness；不支持时安全降级、严禁降级为永久删除）→ 区分他归档与自归档（含中断型自归档纪律）的收尾读回。
   - 明确划清与 `aiw context archive` / `aiw change close` 的边界。
2. **嵌入与安装（`skills/embed.go`、`internal/aiw/skill_install.go`、`internal/aiw/context_cmd.go`）**：
   - 将 `aiw-archive-session` 加入 `skills/embed.go` 嵌入目录。
   - `aiw init --with-context` 与 `aiw context enable` 随 `aiw-context` 一并安装 `aiw-archive-session`（社区 `npx skills add` 优先，离线/缺失/远端尚未发布时自动回退至 Go 内置副本；已安装且与内置一致的 skill 自动幂等跳过，自定义冲突文件仍拒绝覆盖并保护原文件）。
   - `matchesBundledSkill` 升级为校对整个内置 skill 目录的所有文件，避免遗漏配套元数据或静默跳过局部改动。
3. **托管规则与体检（`internal/aiw/agent_context.go`、`internal/aiw/doctor.go`）**：
   - `agentContextRules` 追加单行会话归档规范，引导 Agent 在归档已完成会话前使用 `aiw-archive-session`。
   - `aiw doctor` 新增 `context-archive-session-skill` 检查项：存在时报 `pass`，存量开启 Context 的旧仓缺失时报 `warn`（提示运行 `aiw context enable` 补装，不破坏存量仓库的 `doctor` 退出码兼容）。
4. **文档与交叉引用同步**：
   - 同步更新 `skills/aiw-context/SKILL.md`、`skills/aiw-init/SKILL.md`、`skills/aiw-reference/SKILL.md`、`README.md`、`README.en.md`、`llms.txt`、`docs/development.md`、`docs/guides/ai-integration.md`、`docs/guides/agent-repo.md`、`docs/guides/quickstart.md`、`docs/reference/cli.md` 与 `HANDOFF.md`。

## 兼容性与数据安全边界

- **向后兼容**：默认 `aiw init`（未启用 Context）仍只安装 `aiw-init` 与 `aiw-reference`，行为零变化；存量启用了 Context 的 Agent Repo 再次运行 `aiw context enable` 可在不覆盖已有 `aiw-context` 的前提下幂等补装 `aiw-archive-session`；存量仓未补装时 `aiw doctor` 仅报 `warn` 而非 `fail`。
- **安全边界**：写入 `.aiw/context/` 沿用现有凭据扫描与预算检查门禁；Skill 严格要求在 `aiw context check` 通过后才允许触发 Harness 软归档，禁止编造工具、猜测目标会话 ID 或以永久删除替代归档。

## 验收方法

- 新增/扩展 `internal/aiw/change_context_test.go` 单测：覆盖默认 `init` 不安装、`init --with-context` 与 `context enable` 安装双 skill、存量仓仅缺 `aiw-archive-session` 时的幂等补装、冲突保护、离线兜底与 `doctor` 的 `pass`/`warn` 语义。
- 执行 `go test ./...`、`go vet ./...`、`scripts/build-release.sh` 与文档链接检查。
