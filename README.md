# AIW

**跨仓工作流的 AI 上下文一站式解决方案**

[English](./README.en.md) · [文档中心](./docs/README.md) · [快速上手](./docs/guides/quickstart.md) · [CLI 参考](./docs/reference/cli.md) · [AI 索引 (`llms.txt`)](./llms.txt)

---

AIW 是一个面向多仓库研发与 AI Coding Agent 的轻量级 Go CLI（同时提供零脚本的 npm / `npx` 分发入口）。它把分散在多个业务仓中的代码、上下文、团队 Skills 与跨 Harness 全局规则统一组织起来，让 **Agent 只关心根仓工作流与上下文，业务仓的 worktree 生命周期、隔离与回收由 AIW 确定性维护**。

## 为什么需要 AIW？

在真实的多仓业务开发中，让 AI Agent 跨仓协作通常会遇到三类问题：

1. **多仓工作区混乱**：手动切换多个仓库分支容易污染本地开发目录，缺乏按需求动态挂载/清理的确定性流水线。
2. **跨仓上下文割裂**：业务域知识、跨仓接口决策与多会话进度散落在聊天记录和零散文档中，换一个会话或换一个 Harness 就需要重新对齐。
3. **全局规则难以治理**：Codex、Claude Code、Antigravity 等多个 Agent Harness 各自维护 `AGENTS.md` / 规则文件，公共规范一改就漂移，且容易撑爆上下文 Token 预算。

## 三大核心能力

```text
┌────────────────────────────────────────────────────────────────────────────┐
│ 1. 多仓工作流组织  全集 (aiw.yaml) ─▶ 需求子集 (.aiw/change.yaml)           │
│                   ─▶ 物化 (bare store + worktree + repos/ 符号链接)         │
│                   ─▶ 初始化 (逐仓 setup) ─▶ 回收 (逐仓 cleanup + 风险门禁)   │
├────────────────────────────────────────────────────────────────────────────┤
│ 2. Agent Repo 组织 按业务语义聚合一组关联仓库                                 │
│                   统一沉淀 aiw.yaml metadata、托管 AGENTS.md、业务 Skills、  │
│                   渐进式 Change Context (L0/L1/L2 + ZIP 归档) 与常青文档     │
├────────────────────────────────────────────────────────────────────────────┤
│ 3. 全局规则维护    Segments (片段拆分) ─▶ Compose (按 Profile 组装与控预算)   │
│                   ─▶ Link (托管槽位 + 软链安全分发，同步公共规则、保留定制)   │
└────────────────────────────────────────────────────────────────────────────┘
```

### 1. 多仓工作流组织

- **全集 → 子集 → 物化 → 初始化 → 回收**：在 Agent Repo 的 `aiw.yaml` 中声明固定仓库全集；每个需求在控制面创建的 Change worktree 中通过 `.aiw/change.yaml` 挑选本次需要的业务仓子集。
- **零侵入本地目录**：AIW 在本机数据目录（`~/.local/share/aiw`）为每个业务仓维护独立 bare store 与同名分支 worktree，仅通过 `repos/<name>` 符号链接挂入当前 Change worktree，绝不修改原有本地 checkout。
- **确定性生命周期**：物化后逐仓执行 `setup` 脚本，全部成功方标记 `ready: true`；缩减范围或关闭时逐仓执行 `cleanup`，校验远端分支一致性与未提交改动后再安全释放，同时自动维护 `aiw.code-workspace`。

> 详细说明见 [多仓工作流指南](./docs/guides/multi-repo-workflow.md)。

### 2. Agent Repo 组织

- **按业务语义聚合仓库**：以业务域（如 `account-stack`、`checkout-domain`）为单元建立持久的 Agent Repo，通过 `metadata` 记录各仓职责与标签，新需求到来时 Agent 可依据上下文灵活挑选关联业务仓。
- **统一承载业务通用能力**：集中管理托管跨仓协作规范（`AGENTS.md`）、团队业务 Skills（`.agents/skills/`）与常青业务文档（`docs/`）。
- **渐进式 Change Context（可选）**：通过 `aiw context` 在同一 Change worktree 内跨会话、跨 Harness 沉淀需求、决策、外部资产、阻塞项与分仓切片；支持只读交接摘要导出（`aiw context handoff`）、离线 `o200k_base` Token 预算检查、凭据扫描、严格反哺筛选与不可变 ZIP 归档。统一 Skill 支持[单会话 ADR 沉淀与 Harness 软归档](./skills/aiw/references/archive-session.md)，通过 Context 校验后执行。

> 详细说明见 [Agent Repo 与 Change Context 指南](./docs/guides/agent-repo.md)。

### 3. 全局规则维护（兼容冻结）

新迁移的规则快照使用 `sync-ai-context rules generate/check --source ... --profile ... -o ...`，检查支持 `--fix`。同一快照仅选定一个生成器；`aiw rules` 保持兼容至双端验收且至少一个兼容版本后，另行批准删除。

- **Segments**：将跨仓有效的全局规则拆分为 `sections/<id>.md` 片段，放入独立规则仓进行中心化 Git 版本管理。
- **Compose**：在 `rules/config.yaml` 中按 Harness 定义 `profiles`，使用 `aiw rules generate` / `check` 组装快照并离线核算精确 Token 预算（`o200k_base` / `cl100k_base`）。
- **Link**：基于 `<managed-section-start:id>` / `</managed-section-end:id>` 托管槽位原位更新并透写有效软链，**基础规则多端同步，各 Harness 特定规则完整保留**。可独立运行，无需 `aiw.yaml` 或 Git。

> 详细说明见 [全局规则维护指南](./docs/guides/global-rules.md)。

---

## 快速安装与版本锁定

v1.0.0 为本次待发布版本，以下精确锁版示例在 npm 包或 Release 正式发布后使用。Skill 入口名称有 breaking change，已有项目见 [v1.0.0 Skill 迁移](./docs/guides/agent-repo.md#v100-skill-迁移)。

支持 **macOS（arm64 / x64）** 与 **Linux（arm64 / x64，静态二进制兼容 glibc 与 musl）**。运行时依赖系统 `git`。

### 方式一：npm / npx（推荐，轻松锁版本）

`@chlrc/aiw` 采用与 esbuild / Biome 相同的 `optionalDependencies` 原生二进制分发模式：**零 `postinstall` 脚本、零运行时依赖**，天然兼容 `--ignore-scripts`、pnpm/yarn/bun 与企业内部 npm 镜像。

```bash
# 1. 零安装直接运行（可锁定精确版本）
npx -y @chlrc/aiw@1.0.0 --help

# 2. 全局安装
npm install -g @chlrc/aiw

# 3. 项目级锁定版本（推荐在 Agent Repo 或团队工作区使用）
npm install --save-dev --save-exact @chlrc/aiw@1.0.0
npx aiw version
```

### 方式二：Go 安装 / 源码构建

```bash
go install github.com/KiritoKing/aiw-cli/cmd/aiw@latest
```

### 方式三：GitHub Release 归档 / 纯容器工具链锁

无 Node.js 的纯净容器可从 [GitHub Releases](https://github.com/KiritoKing/aiw-cli/releases)（或团队内部镜像）下载版本化 `.tar.gz` 并核对 `checksums.txt`；`aiw init` 同时会生成 `.aiw/aiw-toolchain.env` 与 `.aiw/bootstrap-aiw.sh`（HTTPS + SHA-256 强校验）。

| 方式 | 适用场景 | 锁版本方式 | 依赖 |
| --- | --- | --- | --- |
| `npx -y @chlrc/aiw@<ver>` | 临时调用、脚本与 Agent 触发 | 命令参数 `@<ver>` | Node 18+ |
| `package.json` `devDependencies` | 团队 Agent Repo / CI 统一版本 | `package-lock.json` / `pnpm-lock.yaml` | Node 18+ |
| `npm install -g @chlrc/aiw` | 开发者本机常驻命令行 | `@chlrc/aiw@<ver>` | Node 18+ |
| `go install` / Release tar.gz | Go 开发者或无 Node 容器 | `@v<ver>` / `.aiw/aiw-toolchain.env` | Go 1.22+ 或 `curl` |

---

## 60 秒速览

### 初始化 Agent Repo 并物化业务仓

```bash
# 1. 初始化业务域 Agent Repo（加 --with-context 可同时启用渐进式上下文）
aiw init ~/agent-repos/account-stack --with-context

# 2. 在 aiw.yaml 声明业务仓全集后，扫描并登记本机已有 checkout
cd ~/agent-repos/account-stack
aiw repo scan ~/Code
aiw repo list

# 3. 在控制面创建的 Change worktree 中挑选本次需求子集并物化
aiw change select --repo web --repo api
aiw change materialize
aiw change status --json

# 4. 需求交付完成后，由控制面 cleanup script 安全释放业务 worktree
aiw change close
```

### 渐进式 Change Context

```bash
aiw context init --title "Account flow" --goal "Align web and API"
aiw context brief --live
aiw context record decision --title "Shared callback" --decision "Web calls API callback" \
  --scope web,api --rationale "Verified against spec" --source-url https://example.org/spec
aiw context recall --repo web --decisions active --open-items
aiw context handoff --live --next "Run retry test before review"
aiw context check
aiw context archive --id 2026-12-account-flow --outcome "Validated and merged"
```

### 全局规则组装与漂移检测

```bash
aiw -C ~/rule-repo rules generate --profile codex -o rules/generated/codex/AGENTS.md
aiw -C ~/rule-repo rules check --profile codex -o rules/generated/codex/AGENTS.md --json
aiw -C ~/rule-repo rules check --profile codex -o rules/generated/codex/AGENTS.md --fix
```

---

## Agent Repo 静态体检

```bash
aiw lint --json
aiw lint --json --fix
```

默认只读、离线、零 LLM。P0 阻断疑似凭据、主分支残留 Change 选择、AGENTS 托管块漂移和超预算、嵌套 Skill、MCP 空凭据。P1 报告上下文与版本锁等治理建议。显式 `--fix` 只更新合法的 AIW 托管块，其余问题保持待处理。详见 [lint 契约](./docs/reference/cli.md#agent-repo-静态-lint)。

## 文档导航

### 面向人类使用者

- [快速上手（10 分钟实战）](./docs/guides/quickstart.md) — 从安装到完成一次完整跨仓 Change 闭环
- [多仓工作流组织](./docs/guides/multi-repo-workflow.md) — 全集/子集/物化/初始化/回收流水线与故障恢复
- [Agent Repo 与 Change Context](./docs/guides/agent-repo.md) — 业务域聚合、Skills、L0/L1/L2 渐进召回与归档
- [全局规则维护](./docs/guides/global-rules.md) — Segments → Compose → Link 规范与 Token 预算治理
- [CLI 命令参考](./docs/reference/cli.md) — 全部命令、标志、退出码、JSON 输出与 Shell 补全
- [配置 Schema 参考](./docs/reference/configuration.md) — `aiw.yaml`、`.aiw/change.yaml`、`rules/config.yaml` 与环境变量

### 面向 AI 开发者与 Agent Harness

- [`llms.txt`](./llms.txt) — 面向 LLM / Agent 的一跳机器可读项目索引
- [AI 与控制面集成指南](./docs/guides/ai-integration.md) — JSON 契约、非交互模式、内置 Skill（`aiw`）与控制面钩子
- [`AGENTS.md`](./AGENTS.md) — 在本仓库内开发 AIW 时需遵循的架构与验证规范
- [开发上下文 (`docs/development.md`)](./docs/development.md) — 现行架构细节、重大变更事前文档与交接规范

---

## 产品边界

AIW 专注做好**跨仓工作区编排、业务上下文管理与模块化规则同步**，并刻意保持清晰边界：

- **不接管控制面**：不创建或删除 Agent Repo 的 Change worktree，不启动 Agent 会话，不接管终端面板。
- **不绑定流程框架**：不内置或解析 OpenSpec 等特定 SDD 格式，`.aiw/change.yaml` 是中立输入接口。
- **不越权交付业务代码**：不在物化期隐式 `fetch`/`clone`，不替业务仓执行 `commit`/`push`/MR 或发布流程。

## 贡献与协议

欢迎提交 Issue 与 Pull Request，参与开发前请阅读 [CONTRIBUTING.md](./CONTRIBUTING.md) 与 [SECURITY.md](./SECURITY.md)。版本变更历史见 [CHANGELOG.md](./CHANGELOG.md)。

本项目基于 [MIT License](./LICENSE) 开源。
