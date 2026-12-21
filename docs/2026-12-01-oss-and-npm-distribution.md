# AIW 开源产品化规范与 npm/npx 分发架构设计

日期：2026-12-01

## 现状

1. **产品定位与文档结构**：
   - AIW 已完成 Go CLI 重写并演进至 `v0.3.0`，具备多仓 worktree 编排、Agent Repo 组织、可选渐进式 Change Context 以及分板块全局规则同步（`aiw rules`）四项核心能力。
   - 当前文档全部平铺在单一 `README.md`（约 250 行）中，缺少分层专题指南、完整参考手册与面向 AI/Agent 的机器可读入口（`llms.txt`）。
   - 仓库缺少开源项目基础治理文件：`LICENSE`、`CONTRIBUTING.md`、`CHANGELOG.md`、`SECURITY.md`、`.github/ISSUE_TEMPLATE/` 与 `.github/PULL_REQUEST_TEMPLATE.md`。
2. **分发与版本锁定**：
   - 当前分发仅支持 `go install`、GitHub Release 压缩包（`.tar.gz` + `checksums.txt`）以及 `.aiw/bootstrap-aiw.sh`（需手工维护 URL 与四个平台 SHA-256）。
   - 前端/全栈与 AI 开发环境普遍具备 Node.js，缺少 `npx` 零安装入口和基于 `package.json` / lockfile 的一键锁版本体验。
   - 历史 Node 版曾在 npmjs.org 发布 `@chlrc/aiw@0.1.2`；当前仓库未维护新 npm 包入口。

## 目标

### 1. 明确产品定位与双友好文档体系

将 AIW 正式定位为 **「跨仓工作流的 AI 上下文一站式解决方案」**，围绕三大核心能力组织文档和对外叙事：

1. **多仓工作流组织**：`全集（aiw.yaml）→ 需求子集（.aiw/change.yaml）→ 物化（worktree + repos/ 符号链接）→ 初始化（逐仓 setup）→ 回收（逐仓 cleanup + 风险门禁）` 流水线，Agent 仅关注根仓 Git，业务仓由 AIW 维护。
2. **Agent Repo 组织**：按业务语义聚合关联仓库，在 Agent Repo 沉淀业务通用的 `aiw.yaml` metadata、托管 `AGENTS.md`、Skills、渐进式 Change Context 与常青文档，支撑新需求按上下文灵活选仓。
3. **全局规则维护（Segments → Compose → Link）**：将跨仓全局规则拆分为可版本管理的片段（`sections/<id>.md`），按 Profile 组装并离线核算 Token 预算，通过托管槽位与软链安全写入分发到多个 Agent Harness，实现基础规则同步与特定规则保留。

同步建立「人类使用者」与「AI 开发者 / Agent」双友好结构：

- 根目录标准开源文件：`LICENSE`（MIT）、`README.md`（中文主文档）、`README.en.md`（英文概览）、`CONTRIBUTING.md`、`CHANGELOG.md`、`SECURITY.md`、`llms.txt`、`.github/` Issue 与 PR 模板。
- 分层文档体系：
  - `docs/README.md`：总索引
  - `docs/guides/quickstart.md`、`multi-repo-workflow.md`、`agent-repo.md`、`global-rules.md`、`ai-integration.md`
  - `docs/reference/cli.md`、`configuration.md`
  - 既有带日期的历史设计记录（`docs/2026-*.md`）保持只读不回写。

### 2. 开放 npm 包与 npx 入口（`optionalDependencies` 模式）

采用业界成熟的 Go/Rust CLI npm 分发架构（参考 esbuild、Biome、Turborepo）：**主包 + 4 个平台二进制子包 + 零 `postinstall` 脚本**。

- **包拓扑**：
  - 主包：`@chlrc/aiw`（提供 `bin: { "aiw": "bin/aiw" }` 与轻薄 Node 启动器 `lib/resolve.js`）
  - 平台子包（精确锁定与主包一致的版本号，声明在主包 `optionalDependencies`）：
    - `@chlrc/aiw-darwin-arm64`（`os: ["darwin"]`, `cpu: ["arm64"]` ← Go `darwin/arm64`）
    - `@chlrc/aiw-darwin-x64`（`os: ["darwin"]`, `cpu: ["x64"]` ← Go `darwin/amd64`）
    - `@chlrc/aiw-linux-arm64`（`os: ["linux"]`, `cpu: ["arm64"]` ← Go `linux/arm64`）
    - `@chlrc/aiw-linux-x64`（`os: ["linux"]`, `cpu: ["x64"]` ← Go `linux/amd64`）
- **Linux 兼容性**：Go 制品通过 `CGO_ENABLED=0` 静态编译，同一 `linux-x64` / `linux-arm64` 二进制同时兼容 glibc 与 musl（Alpine），无需拆分 `libc` 子包。
- **零运行时依赖与零 `postinstall`**：
  - 安装期不执行任意脚本、不向 GitHub Releases 发起二次网络下载；天然兼容 `--ignore-scripts`、pnpm/yarn/bun/npm、企业私有 npm 镜像（如 BNPM / Verdaccio / Artifactory）与离线缓存。
- **进程转发语义**：
  - `npm/aiw/bin/aiw` 解析对应平台包内的 `bin/aiw`（支持 `AIW_BINARY_PATH` 覆盖以便本地测试与定制二进制），以 `stdio: 'inherit'` 启动 Go 二进制，转发 `SIGINT`/`SIGTERM`/`SIGHUP`，完整透传退出码（包括 `aiw rules check` 的 0/1/2 语义）与信号终止状态。
  - 当运行在不支持的平台或用户禁用了 optionalDependencies 时，输出可操作的诊断错误与修复建议。

## 影响范围

- **新增目录与脚本**：
  - `npm/aiw/`：主包源码（`package.json`、`bin/aiw`、`lib/resolve.js`、`test/resolve.test.mjs`），保持仓库根目录为纯净 Go 模块。
  - `scripts/package-npm.mjs`：从 `dist/aiw-<os>-<arch>` 构建并暂存全部 5 个 npm 包至 `dist/npm/`，支持 `--pack` 生成 `.tgz` 归档与校验。
  - `scripts/publish-npm.mjs`：按「先 4 个平台子包，后主包 `@chlrc/aiw`」顺序发布，支持 `--dry-run`、`--tag`、`--registry`、`--provenance`。
- **CI / 发布流水线（`.github/workflows/ci.yml`）**：
  - `verify` 任务新增 Node.js 单元测试、npm 打包校验与打包后真实二进制执行冒烟测试（PR 与 `master` 均覆盖）。
  - `release` 任务保持原有 GitHub Release（`.tar.gz` + `checksums.txt`）行为不变。
  - 新增 `publish-npm` 任务，在 `v*` tag 发布中将 5 个包发布到 npmjs.org（支持 `NPM_TOKEN` 与 GitHub OIDC `--provenance`）。
- **文档与仓库治理文件**：
  - 根目录：`LICENSE`、`README.md`、`README.en.md`、`CONTRIBUTING.md`、`CHANGELOG.md`、`SECURITY.md`、`llms.txt`、`AGENTS.md`（补充 npm 与 docs 说明）、`HANDOFF.md`。
  - `.github/`：Issue 模板与 PR 模板。
  - `docs/`：`README.md`、`guides/*.md`、`reference/*.md`、`development.md`。
- **Go 源码**：不改变任何已有 Go CLI 命令语义、持久化格式、worktree 生命周期或本机数据布局。

## 兼容与迁移

- **与历史 `@chlrc/aiw@0.1.2` 兼容**：npm 线上历史版本为 `0.1.2`，Go 版最新 tag 为 `v0.3.0`，后续从 `0.3.0` 或 `0.4.0` 发布可直接平滑升级，无版本冲突。
- **既有安装方式保留**：`go install`、GitHub Release 二进制与 `.aiw/bootstrap-aiw.sh` 均继续完整保留，适用于无 Node.js 的纯净容器环境；文档明确对比各方式适用场景。
- **向后兼容脚本**：`scripts/build-release.sh` 保持原有输入/输出契约不变，`scripts/package-npm.mjs` 消费其生成的 `dist/aiw-*` 制品。

## 数据与安全边界

- **无 `postinstall` 供应链风险**：npm 安装期不执行下载或写操作，二进制完整性由 npm registry tarball 哈希（`integrity` / lockfile）与可选 `--provenance` 签名保障。
- **凭据隔离**：`scripts/publish-npm.mjs` 仅消费外部注入的 npm 认证（环境变量 `NPM_TOKEN` 或本机登录态），不在仓库、日志或打包产物中写入或回显任何令牌。
- **包内容最小化**：每个平台包仅包含 `package.json`、`bin/aiw`、`README.md` 与 `LICENSE`；主包仅包含 `package.json`、`bin/aiw`、`lib/resolve.js`、`README.md` 与 `LICENSE`，不包含测试或仓库内部文件。
- **不扩大外部写入**：本地开发与验收仅执行打包、本地 tarball 安装测试与 `npm publish --dry-run`，不在未授权时触发真实远端发布或 Git push。

## 验收方法

1. Go 基线保持全绿：`go test -race -timeout 5m ./...`、`go vet ./...`、`AIW_VERSION=v0.3.0 scripts/build-release.sh`。
2. npm 启动器单测通过：`node --test npm/aiw/test/*.test.mjs`（覆盖平台映射、错误诊断、`AIW_BINARY_PATH` 覆盖、退出码 0/1/2 透传、信号转发与参数透传）。
3. 端到端本地打包与真实安装验收：
   - 运行 `node scripts/package-npm.mjs --version v0.3.0 --pack`，校验 5 个包的 `package.json`、`os`/`cpu`、`optionalDependencies` 版本一致、`bin/aiw` 可执行权限及 tarball 内容。
   - 在临时目录从生成的本地 `.tgz` 离线安装主包与当前平台子包，真实运行 `./node_modules/.bin/aiw version`、`--help`、`doctor --json` 与 `rules check` 退出码，确认版本为 `v0.3.0` 且无异常。
   - 运行 `node scripts/publish-npm.mjs --dry-run` 验证发布顺序（平台子包优先于主包）与 CLI 参数处理。
4. CI 与文档核对：
   - 校验 `.github/workflows/ci.yml` YAML 语法与 shell/node 片段。
   - 核对所有新增文档的相对链接有效性、CLI 命令/参数与 Go 源码一致，以及 `git diff --check` 无空白错误。
