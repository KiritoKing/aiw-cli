# Opt-In Change Context 渐进式上下文机制设计

- 日期：2026-11-30
- 目标版本：`v0.3.0`
- 状态：设计定稿，准备实现

## 1. 现状与问题

当前 AIW 负责 Agent Repo 的业务仓登记、`.aiw/change.yaml` 选择、worktree 物化、生命周期脚本、VS Code 多仓工作区、`AGENTS.md` 多仓 Git 规则同步及 `aiw rules` 规则快照。Change 期间的跨会话记忆依赖团队自建脚本或手工维护单份文档，存在四个痛点：

1. **跨 Session / 跨 Harness 断层**：同一 Change worktree 常由多个独立会话与不同 Harness（AGY、Claude Code、Codex、Cursor、Riff 等）交替协作，无法依赖会话窗口继承。
2. **上下文膨胀与漂移**：单一手工 Markdown 随讨论增长，新会话冷启动要么全量读取浪费数千 Token，要么跳过阅读导致失忆；新旧决策混杂。
3. **归档检索噪音与合并冲突**：需求完成后直接留存明文上下文目录既会让 `rg` / `git grep` / IDE 搜索充满历史噪音，也会因共享索引文件导致并行 Change 合入主分支时冲突。
4. **生命周期缺口**：`aiw change close` 释放 worktree 时未检查活跃上下文是否已归档，控制面清理工作树容易误删需求沉淀。

## 2. 目标行为（Opt-In）

将 Change Context 上升为 AIW 的正式、**可选开启（opt-in）**机制，默认关闭以 100% 兼容存量 Agent Repo：

1. **配置显式开启（`aiw.yaml`）**
   ```yaml
   context:
     enabled: true              # 默认 false（opt-in）
     indexMaxTokens: 1000       # L0 index.md o200k_base Token 上限，默认 1000
     indexMaxBytes: 4800        # L0 index.md 字节上限，默认 4800
     repoSummaryMaxRunes: 80    # L0 单仓摘要长度上限，默认 80
     docsDirs: ["docs"]         # recall --query 联合检索及反哺目标常青目录，默认 ["docs"]
     archiveDir: ".aiw/archive" # 不可变 zip 归档目录，默认 ".aiw/archive"
     closeGate: true            # change close 未归档门禁，enabled=true 时默认 true
   ```
   - 未开启时：`aiw init`、`aiw agents sync`、`aiw change close` 保持既有行为不变；`aiw doctor` 仅报告 `context: info (disabled)`；除 `aiw context enable` 外其余 `aiw context` 子命令返回明确启用提示。
   - 开启方式：手动在 `aiw.yaml` 写入 `context.enabled: true` 后运行 `aiw agents sync`，或直接运行 `aiw context enable [--skip-skills]`（或新建仓时 `aiw init <path> --with-context`）。

2. **多层渐进式披露模型**
   - **L0 路由卡片（`.aiw/context/index.md`）**：由 CLI 从结构化真值确定性渲染，受 `o200k_base` 精确 Token 预算、字节上限与单仓摘要长度上限约束；仅含目标、阶段焦点、核心需求点、活跃仓一句话状态（参考仓折叠为单行）、活跃阻塞、自由专题计数与 L1/L2 按需召回指针。
   - **L1 结构化真值（`.aiw/context/state.json`、`assets.json`、`decisions.json` + 自动渲染 `decisions.md`）**：机器可靠读写的 JSON 单一真值；资产按 URL/ID 自动去重 upsert；决策支持 `durability`（`change_only` 默认 / `long_term`）和 `--supersedes` 双向废止链。
   - **L2 自由书写切片与审计流（`.aiw/context/repos/<repo>.md`、`.aiw/context/topics/<slug>.md`、`timeline.jsonl`）**：允许自由编写架构图、字段矩阵、联调分析，不强迫硬套 Schema；`timeline.jsonl` 为追加式事件流，常规召回默认不读。
   - **常青记忆层（`docs/` 等 `docsDirs`）**：跨需求长期知识；`aiw context recall --query` 默认联合检索 `docsDirs`（返回命中行号与摘要，不倾倒全文）。
   - **L3 不可变归档层（`.aiw/archive/<YYYY-MM>-<slug>.zip`）**：每个已完成 Change 独占一个确定性单文件 `.zip`（排序成员、规范时间戳与权限），日常 `rg` / `git grep` / IDE 自动忽略零噪音，多分支并行合入主干零合并冲突；`aiw context recall --archives` / `--archive <id>` / `--include-archive` 通过 Go `archive/zip` 在内存中免解压穿透读取。

3. **CLI 命令面（`aiw context`）**
   - `aiw context enable [--skip-skills]`：在 `aiw.yaml` 启用 `context.enabled: true`，同步 `AGENTS.md` 托管块并安装 `aiw-context` Skill。
   - `aiw context init [--title --goal --stage --focus] [--json]`：幂等初始化 `.aiw/context/`。
   - `aiw context brief [--live] [--json]`：输出 L0 路由卡片；`--live` 融合当前 Change 各业务仓实时 Git 分支/HEAD/dirty 状态捕捉漂移。
   - `aiw context recall [--repo --topic --kind --decisions --open-items --requirements --query --include-docs --include-archive --archives --archive --file --history --limit] [--json]`：精准按需切片召回。
   - `aiw context record meta|requirement|asset|decision|open-item|repo|topic|note [--actor --harness] [--json]`：零读取成本结构化 upsert、原子写、自动重建 L0/L1 视图、记录 `timeline.jsonl`。
   - `aiw context rebuild [--json]`：从 JSON 真值确定性重新渲染 `index.md` 和 `decisions.md`。
   - `aiw context check [--max-tokens --max-bytes] [--json]`：校验 JSON 结构、URL/ID 唯一性、`supersedes` 引用、`index.md` 同步与 `o200k_base` 预算、单仓摘要长度、全目录疑似密钥扫描、`.aiw/change.yaml` 选仓覆盖率。
   - `aiw context promote-candidates [--json]`：**高门槛默认拒绝（Default-Deny）确定性前置硬筛**，剔除所有 MR/流水线/阻塞/废止决策/无依据条目，仅输出满足长期硬信号（`durability=long_term` 或带依据/来源的跨仓生效决策或跨仓拓扑变化）的极少数候选及 5 条宁缺毋滥红线；无候选时返回 0 项。
   - `aiw context archive [--id YYYY-MM-slug] [--outcome "..."] [--promoted "..."] [--force] [--json]`：强制执行安全检查（密钥泄露不可跳过），在包内冻结生成 `summary.md`，写出确定性 `.aiw/archive/<id>.zip`（拒绝覆盖已有同名归档），随后清空活跃区 `.aiw/context/`。

4. **规则、Skill 与生命周期联动**
   - **`AGENTS.md`（`internal/aiw/agent_context.go`）**：`syncAgentInstructions` 读取 `aiw.yaml`；`context.enabled: true` 时在 `<!-- aiw:start -->` 托管块内包含精炼的 Change Context 渐进披露、里程碑无感沉淀、高门槛反哺与归档规则；关闭时仅保留多仓 Git 规则。
   - **Skill（`skills/aiw-context/SKILL.md`）**：随 `skills/embed.go` 嵌入二进制；`aiw init --with-context` 与 `aiw context enable` 自动安装（优先社区 `npx skills add`，离线/缺失 Node 时使用内置副本兜底，不覆盖已有冲突文件）。
   - **`aiw change close`**：当 `context.enabled` 且 `closeGate` 开启且 `.aiw/context/` 仍有未归档数据时，将其加入关闭风险列表并要求交互确认或显式传入 `--allow-unarchived` 才放行。
   - **`aiw doctor`**：开启时校验 `AGENTS.md` 上下文规则、`aiw-context` Skill 存在性，并在存在 `.aiw/context/` 时执行预算与安全健康检查。

## 3. 受影响的文件与模块

- `internal/aiw/config.go`：`ProjectConfig.Context` 与严格 YAML 校验。
- `internal/aiw/context_types.go` / `context_store.go` / `context_cmd.go` / `context_archive.go`：`aiw context` 完整实现、JSON/Markdown 渲染、秘密扫描、高门槛筛选与 `.zip` 归档/检索。
- `internal/aiw/agent_context.go`：按 `aiw.yaml` opt-in 状态生成托管规则。
- `internal/aiw/skill_install.go`、`skills/embed.go`、`skills/aiw-context/SKILL.md`、`skills/aiw-init/SKILL.md`、`skills/aiw-reference/SKILL.md`：Skill 分发与文档同步。
- `internal/aiw/project_commands.go`、`cli.go`、`completion.go`：`init --with-context`、`context` 命令树与补全。
- `internal/aiw/close.go`、`doctor.go`：`--allow-unarchived` 关闭门禁与健康体检。
- `internal/aiw/change_context_test.go`：全覆盖单元测试与集成测试。
- `docs/development.md`、`README.md`、`HANDOFF.md`。

## 4. 兼容、迁移与数据安全边界

- **向后兼容**：现有 `aiw.yaml` 无需修改即可继续使用，默认 `context.enabled = false`；旧 `.aiw/context/` 目录（由过渡脚本 `aiw_context.py` 生成的 `state.json`/`assets.json`/`decisions.json`/`repos/*.md`/`timeline.jsonl`）与 Go 原生 schema 完全兼容，直接无缝承接。
- **数据安全**：
  - 写入和 `check`/`archive` 强制扫描常见凭据模式（JWT、Bearer token、Private key、PAT、`sk-`、AWS key、内联 cookie/password/authorization/session_id），命中即拒绝写入/归档；
  - 所有文件更新采用同目录临时文件 + `fsync`/原子替换，不跟随或覆盖符号链接；
  - 归档拒绝覆盖已有同名 `.zip`，且只有在 `.zip` 成功落盘并校验可读后才清空 `.aiw/context/`；
  - `archive` 与 `promote-candidates` 绝不隐式执行 `git commit` / `git push` / 修改远程分支。

## 5. 验收方法

1. `go test -race -timeout 5m ./...` 与 `go vet ./...` 全绿，覆盖 opt-in 默认关闭/开启、L0/L1/L2/L3 渐进召回、精确 Token 预算、摘要限长、自由专题、`docs/` 联合检索、URL 去重、`--supersedes`、密钥拦截、`promote-candidates` 硬筛、`.zip` 确定性打包与免解压检索、`change close` 未归档阻断与 `--allow-unarchived`、`agents sync` 动态块与 `doctor` 体检。
2. `scripts/build-release.sh` 交叉构建四平台二进制并通过真实二进制子进程验证。
3. 推送 `v0.3.0` tag 后，确认 GitHub Actions Release 产出归档与 `checksums.txt`，并将本机所有 AIW Agent Repo 升级至 `v0.3.0` 验证通过。
