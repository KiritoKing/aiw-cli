# Changelog

本文件记录 AIW 的版本演进，遵循 [Keep a Changelog](https://keepachangelog.com/zh-CN/1.1.0/) 与 [Semantic Versioning](https://semver.org/lang/zh-CN/)。

## [Unreleased]

## [1.0.0] - 待发布

### Breaking changes

- 新的 Skill 分发入口统一为 `aiw`。调用、安装和发现入口中的 `aiw-init`、`aiw-reference`、`aiw-context` 需要切换到新名称。原有安装文件和用户定制内容不会被自动删除或覆盖；迁移步骤见 [Agent Repo 指南](docs/guides/agent-repo.md#v100-skill-迁移)。
- Agent Repo 的版本锁建议升级至 1.0.0；托管块可通过 `aiw agents sync` 或 `aiw lint --fix` 更新。Context v1 数据和已有 CLI 命令继续兼容。

### Added

- 统一 Skill 增加单会话 ADR 与里程碑沉淀、Context 校验门禁及 Harness 可逆软归档 reference。
- 新增零 LLM `aiw lint`、P0/P1 诊断及显式安全 `--fix`。
- 全局规则命令 `aiw rules` 兼容冻结，迁移由 sync-ai-context 承接；同一快照只使用一个写入者。

- **Change Context 只读交接导出（`aiw context handoff`）**：
  - 新增 `aiw context handoff [--next <action>] [--live] [--json]`，从同一份活跃 v1 上下文导出 Markdown 或 JSON 交接摘要，并复用 `change status` 汇总根仓与业务仓就绪/改动概况。
- **开源产品化与双友好文档体系**：
  - 确立「跨仓工作流的 AI 上下文一站式解决方案」产品定位，围绕多仓工作流组织、Agent Repo 组织与全局规则维护（Segments → Compose → Link）重构文档结构。
  - 新增开源治理文件：`LICENSE`（MIT）、`CONTRIBUTING.md`、`CHANGELOG.md`、`SECURITY.md`、`.github/ISSUE_TEMPLATE/` 与 `.github/PULL_REQUEST_TEMPLATE.md`。
  - 新增面向 AI Agent 的项目入口 [`llms.txt`](./llms.txt) 与英文门面文档 [`README.en.md`](./README.en.md)。
  - 新增分层文档目录：`docs/README.md`、`docs/guides/`（快速上手、多仓工作流、Agent Repo、全局规则、AI 集成）与 `docs/reference/`（CLI 手册、配置 Schema 参考）。
- **npm / npx 原生二进制分发（`optionalDependencies` 模式）**：
  - 新增主包 `@chlrc/aiw`（`npm/aiw/`）与 4 个平台二进制子包（`@chlrc/aiw-darwin-arm64`、`@chlrc/aiw-darwin-x64`、`@chlrc/aiw-linux-arm64`、`@chlrc/aiw-linux-x64`），零 `postinstall` 脚本、零运行时依赖。
  - 新增 `scripts/package-npm.mjs`、`scripts/publish-npm.mjs` 与 `npm/aiw/test/resolve.test.mjs`。
  - 升级 `.github/workflows/ci.yml`：PR/`master` 自动执行 npm 打包与离线安装冒烟测试；`v*` tag 自动发布 GitHub Release 与 npm 包（支持 `--provenance`）。

## [0.3.0] - 2026-11-30

### Added

- **Opt-In Change Context（`aiw context`）**：
  - 新增 `context enable`、`init`、`brief`、`recall`、`record`（`meta`/`requirement`/`open-item`/`asset`/`decision`/`repo`/`topic`/`note`）、`rebuild`、`check`、`promote-candidates` 与 `archive`。
  - 新增 `aiw init --with-context` 及内置 `aiw-context` Skill；兼容过渡版 schema v1。
  - 离线 `o200k_base` L0 Token 预算检查、活跃区凭据扫描、确定性不可变 ZIP 归档与 `change close --allow-unarchived` 关闭门禁。
- **模块化全局规则维护（`aiw rules`）**：
  - 新增 `aiw rules generate` 与 `aiw rules check`（含 `--fix`、`--json`、严格 YAML 校验与离线 `o200k_base`/`cl100k_base` Token 预算统计）。
  - 支持托管槽位原位更新、槽位外原始内容保留、软链安全透写与目录锁并发保护。

## [0.2.0] - 2026-11-20

### Added

- **VS Code 多仓工作区同步**：`init`/`materialize`/`repair` 默认生成并本机忽略 `aiw.code-workspace`，新增 `aiw workspace sync` 与 `vscode.autoSync` 配置项。
- **CLI 现代化与动态补全**：基于 Cobra 重构命令树，新增 `-C/--cwd`、`--verbose`、`--no-input`、`--no-color`、`aiw completion zsh|bash|fish|powershell`、`aiw change list`、`aiw doctor` 与 Lipgloss/Huh 终端交互体验。
- **逐仓生命周期配置与恢复**：`aiw.yaml` 支持逐仓 `setup` / `cleanup` 脚本，新增 `aiw change setup`、`aiw change cleanup` 及删除配置项后的安全回退清理。

## [0.1.0] - 2026-09-20

### Added

- **Go CLI 核心重写**：建立 Agent Repo（`aiw.yaml`）→ 需求子集（`.aiw/change.yaml`）→ 业务仓 bare store 与 worktree 物化（`repos/<name>`）→ 风险门禁关闭的核心多仓工作流。
- **Agent 协作与工具链**：新增 `aiw init`、`aiw agents sync`、`aiw repo register/scan/list/sync`、`aiw change select/add-repo/remove-repo/materialize/repair/status/path/open/close`、`aiw version` 及内置 `aiw-init` / `aiw-reference` Skills。
- **可复现发布流水线**：新增 `scripts/build-release.sh`、`.github/workflows/ci.yml`（四平台 GitHub Release 与 `checksums.txt`）及 `.aiw/bootstrap-aiw.sh` 工具链锁。
