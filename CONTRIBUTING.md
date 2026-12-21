# Contributing to AIW

感谢你对 AIW 的关注与贡献！本文档面向人类贡献者与 AI 研发协作（AI 开发者还可同时阅读根目录 [`AGENTS.md`](./AGENTS.md) 与 [`llms.txt`](./llms.txt)）。

## 开发前置

- Go `1.22+`
- Git CLI（系统 `git`，可用 `AIW_GIT` 指定特定路径）
- Node.js `18+`（用于测试与打包 `@chlrc/aiw` npm 分发包）

## 仓库结构

```text
.
├── cmd/aiw/            # Go CLI 入口
├── internal/aiw/       # 核心实现与单元/集成测试
├── skills/             # 内置嵌入的 Agent Skills（aiw-init / aiw-reference / aiw-context）
├── npm/aiw/            # @chlrc/aiw npm 启动器源码与单测
├── scripts/            # 多平台交叉编译与 npm 打包/发布脚本
├── docs/               # 分层用户文档、参考手册、开发上下文与带日期设计记录
├── .github/            # CI/Release 工作流与 Issue/PR 模板
├── AGENTS.md           # 面向 AI 开发者的仓库协作规范
└── llms.txt            # 面向 AI Agent 的项目快速索引
```

## 开发与验证

### Go CLI 验证

```bash
go test -race -timeout 5m ./...
go vet ./...
scripts/build-release.sh
```

> 若 macOS 系统 `git` 受 Xcode 许可提示阻塞，可指定 `AIW_GIT=/Library/Developer/CommandLineTools/usr/bin/git go test ./...`。

### npm 包与 npx 入口验证

```bash
# 运行 npm 启动器单测
node --test npm/aiw/test/*.test.mjs

# 交叉编译并暂存 + 打包 5 个 npm 包（输出到 dist/npm/）
AIW_VERSION=v0.3.0 scripts/build-release.sh
node scripts/package-npm.mjs --version v0.3.0 --pack

# 演练发布顺序（不实际推送）
node scripts/publish-npm.mjs --dry-run
```

## 重大变更规范

涉及以下任一变化时，**开始编码前**必须先在 `docs/` 新增带日期的设计记录（`docs/YYYY-MM-DD-<topic>.md`）：

- 产品边界或核心工作模型调整
- CLI 命令契约、参数或退出码变更
- 配置文件或本机持久化格式变更
- worktree 生命周期、数据清理或失败恢复语义变更
- 发布流水线或分发渠道变更

设计记录需写明：**现状、目标、影响范围、兼容/迁移方式、数据安全边界、验收方法**。既有的带日期历史文档不回写。更多细节见 [`docs/development.md`](./docs/development.md)。

## 提交与 Pull Request

1. 保持提交语义清晰、范围聚焦，不要夹带无关的本地改动或临时构建产物（`dist/`、`build/`）。
2. 面向用户的行为变化需同步更新 `README.md` 与对应 `docs/` 文档。
3. 交付前更新根目录 `HANDOFF.md`，只保留当前活动的有效上下文与真实可复现的验证结果。
4. PR 需通过 `.github/workflows/ci.yml` 中的 Go 测试、vet、交叉编译及 npm 打包冒烟测试。

## 发布流程（维护者）

1. 确认 `master` 上 CI 全绿且 `CHANGELOG.md` 已整理待发布内容。
2. 同步 `npm/aiw/package.json` 版本号（如需要），打 tag 并推送：
   ```bash
   git tag v0.4.0
   git push origin v0.4.0
   ```
3. GitHub Actions 自动执行：
   - `verify`：Go 测试、vet、四平台编译、npm 单测与 Linux 打包安装冒烟测试；
   - `release`：创建同名 GitHub Release，上传四个平台 `.tar.gz` 与 `checksums.txt`；
   - `publish-npm`：在配置了仓库 Secret `NPM_TOKEN`（具备 `@chlrc` scope 发布权限）后，先发布 4 个平台子包，再发布 `@chlrc/aiw` 主包（附带 `--provenance`）。
4. 如需发布到团队内部私有 npm 镜像，可在本地执行：
   ```bash
   AIW_VERSION=v0.4.0 scripts/build-release.sh
   node scripts/package-npm.mjs --version v0.4.0
   node scripts/publish-npm.mjs --registry https://your-registry.example.com/
   ```
