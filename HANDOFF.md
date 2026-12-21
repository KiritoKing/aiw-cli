# AIW Handoff

2026-12-21 · 开源产品化规范与 `@chlrc/aiw` npm/npx 原生分发（已同步 `origin/master` 含 `context handoff`）

## 已实现

- **开源产品化与双友好文档体系**：确立「跨仓工作流的 AI 上下文一站式解决方案」定位，围绕多仓工作流组织、Agent Repo 组织与全局规则维护（Segments → Compose → Link）重构文档。设计记录见 [OSS & npm Distribution](docs/2026-12-01-oss-and-npm-distribution.md)。
  - 根目录新增 `LICENSE`（MIT）、`README.en.md`、`CONTRIBUTING.md`、`CHANGELOG.md`、`SECURITY.md`、`llms.txt`，并重写 `README.md` 与 `.github/ISSUE_TEMPLATE/`、`.github/PULL_REQUEST_TEMPLATE.md`。
  - `docs/` 下新增总索引 `docs/README.md`、5 篇专题指南（`docs/guides/quickstart.md`、`multi-repo-workflow.md`、`agent-repo.md`、`global-rules.md`、`ai-integration.md`）与 2 篇参考手册（`docs/reference/cli.md`、`configuration.md`），同步更新 `docs/development.md` 与 `AGENTS.md`，并完整补齐 PR #3 新增的 `aiw context handoff` 文档覆盖。
- **npm / npx 原生二进制分发（`optionalDependencies` 模式）**：
  - 新增 `npm/aiw/`（`@chlrc/aiw` 零 `postinstall` 启动器、`lib/resolve.js`、`bin/aiw` 与 `test/resolve.test.mjs`），通过 `optionalDependencies` 绑定 4 个平台静态二进制子包（`@chlrc/aiw-darwin-arm64`、`@chlrc/aiw-darwin-x64`、`@chlrc/aiw-linux-arm64`、`@chlrc/aiw-linux-x64`）。
  - 新增 `scripts/package-npm.mjs`（消费 `dist/aiw-*` 暂存并打包全部 5 个包）与 `scripts/publish-npm.mjs`（按「先 4 个平台子包，后主包」顺序发布，支持 `--dry-run`、`--tag`、`--registry`、`--provenance`、`--ignore-existing`）。
  - 升级 `.github/workflows/ci.yml`：PR/`master` 自动执行 npm 单测、打包与 `--ignore-scripts --offline` 本地 tarball 安装冒烟测试；`v*` tag 在 GitHub Release 之后执行 `publish-npm`（需配置仓库 Secret `NPM_TOKEN`）。

## 已验证

- 已变基至 `origin/master`（`52d7576`，包含 PR #3 `aiw context handoff`）。
- `go test -race -timeout 5m ./...`（106.9s）与 `go vet ./...` 全部通过。
- `node --test npm/aiw/test/*.test.mjs` 9/9 通过（平台映射、错误诊断、`AIW_BINARY_PATH` 覆盖、退出码 0/1/2 与 `SIGTERM` 转发）。
- `AIW_VERSION=v0.3.0 scripts/build-release.sh` + `node scripts/package-npm.mjs --version v0.3.0 --pack` + `node scripts/publish-npm.mjs --dry-run` 通过；确认 4 个平台包先于 `@chlrc/aiw` 主包发布且包体仅含最小发布文件。
- 本机 macOS arm64 临时目录执行 `npm install --ignore-scripts --offline` 安装打包生成的 `chlrc-aiw-darwin-arm64-0.3.0.tgz` 与 `chlrc-aiw-0.3.0.tgz`，验证 `./node_modules/.bin/aiw version`（`v0.3.0`）、`--help`、`context handoff --help`、`doctor --json` 及 `rules check` 退出码 `2` 透传均通过。
- YAML 语法校验（`.github/workflows/ci.yml` 与 3 个 Issue 模板）与 18 篇文档共 95 条相对链接校验全部通过；`git diff --check` 无异常；临时构建目录 `dist/` 已清理。

## 后续与未验证项

- **未在远端执行**：尚未向 npmjs.org 实际发布 `@chlrc/aiw` 及 4 个平台子包，也未在远端执行首次 `npx -y @chlrc/aiw@<ver>` 拉取验证。
- **下一步**：
  1. 确认本 PR 的 GitHub Actions `verify` 检查全绿后合入 `master`。
  2. 在 GitHub 仓库 Settings → Secrets 中配置具备 `@chlrc` scope 发布权限的 `NPM_TOKEN`（Granular Access Token）。
  3. 打新版本 tag（如 `v0.4.0`，同步更新 `npm/aiw/package.json` 版本号与 `CHANGELOG.md`）推送触发 GitHub Release + npm 自动发布，或在本机登录后执行 `AIW_VERSION=v0.4.0 scripts/build-release.sh && node scripts/package-npm.mjs --version v0.4.0 && node scripts/publish-npm.mjs`。
