# AIW 当前开发上下文

本文记录当前 Go 实现与 npm 分发的开发边界与交接约定。`docs/` 中已有日期的旧设计和工作日志是只读历史记录；判断现行命令行为时，以源码、测试和 [`docs/README.md`](./README.md) 索引的现行指南/参考手册为准。

## 当前架构

### Go CLI 核心

- 上层控制面创建 Agent Repo 的 Change worktree、运行 SDD 流程并分发任务。AIW 读取该 worktree 的 `.aiw/change.yaml`，在本机托管的业务仓中创建同名分支与 worktree，并在 `repos/` 下建立符号链接。
- Agent Repo 的初始 SDD 与跨仓知识由团队自己的提示词和工具维护；它们可以记录候选仓库，但只有 `aiw.yaml` 声明的仓库可被 AIW 物化。
- Agent Repo 的 `aiw.yaml` 声明可用仓库；业务仓本机注册信息及 Change 执行状态保存在 `AIW_HOME`。物化不隐式 fetch 或 clone，不修改作为注册来源的原 checkout。
- 每仓可选的 `metadata` 是项目自定义的静态信息，AIW 解析并经 `repo list --json` 提供，但不据此改变 Git、worktree 或脚本行为。仓库 ID、remote 和 base 只在 `aiw.yaml` 维护。
- 每次物化在结构调整完成后执行选中仓库的 setup；全部成功才就绪。仓库移出范围或 `change close` 释放业务 worktree 前执行 cleanup。脚本定义取自当前 Change 工作区的 `aiw.yaml`，包括当前未提交的内容。已有业务 worktree 保留创建时的基线 SHA。选仓协调时记录 cleanup 定义。已从清单删除的仓库释放时优先使用登记的 Store 与保存的 cleanup，旧状态再按 HEAD、远端跟踪基线和本地基线顺序查询。
- `change close` 由控制面的 cleanup script 调用。它负责业务 worktree 的检查和释放；只有成功后，控制面才能移除根 worktree。AIW 不接管根 worktree、SDD、Agent 或代码交付流程。
- `init` 维护根仓 `AGENTS.md` 中由 AIW 标记的协作规则，生成 `.aiw/aiw-toolchain.env` 和 `.aiw/bootstrap-aiw.sh`，默认通过社区 `npx skills add` 安装 AIW skills；无 Node/npx 时仅用内置 Go 副本补齐缺失文件。版本锁必须由团队填写制品地址和 Release 校验和后提交；bootstrap 在校验完成前不下载。已有仓库使用 `agents sync` 更新标记区块；skill 后续升级由社区工具或用户工具负责。
- `rules generate/check` 独立加载规则仓的 `rules/config.yaml` 和 profile 选中的模块。`rules_config.go` 在 YAML Node 层校验键和字段，`rules.go` 复用现有托管槽位并统计整份快照的 Token 数。`rules_output.go` 解析输出软链、保护源路径，并在写入前和原子替换前比对输出身份与原文。同目录写入使用目录锁协调并发 AIW 进程，临时文件在替换前同步到磁盘。
- `internal/aiw/vscode_workspace.go` 按当前 worktree 的 `aiw.yaml` 生成根目录 `aiw.code-workspace`，包含根仓和全部配置子仓的相对路径；不按 Change 选择过滤，不读取原 checkout 路径。`init`、`materialize`/`repair` 的协调流程默认同步，`vscode.autoSync: false` 仅关闭自动入口；`workspace sync` 显式整份覆盖。输出通过本机 Git `info/exclude` 精确忽略，更新共用锁保护的 exclude 时保留原内容，不改变 `.gitignore`、业务 worktree 和 Change 状态格式。
- Change Context 是 `aiw.yaml` 的 opt-in 能力。`init` 安装统一的 `aiw` skill 与 references；`--with-context` 和 `context enable` 仍负责启用上下文和生成协作规则。会话归档协议位于统一 Skill 的 `references/archive-session.md`，先沉淀 ADR 和里程碑并验证 `context check` 返回 `ok`，再由 Harness 软归档会话。既有 Skill 文件由原安装器在授权后迁移，AIW 保留原有文件。
- `lint.go` 在 Agent Repo 内执行离线静态 P0/P1 检查，默认只读，显式修复只更新 AIW 托管块，复用离线 tokenizer 和 rules_output 原子写入保护。全局规则命令冻结兼容，迁移由 sync-ai-context 承接。
- `context_types.go` 和 `context_store.go` 使用兼容 Python 过渡版的 v1 JSON 字段，保留现有仓库切片和时间线。命令按真实 worktree 路径使用本机 Context 锁，暂存并同步同目录临时文件后按文件原子替换，初始化时最后发布 `state.json`。即使跨进程断在多个文件的替换间，结构化真值仍可用 `check` 检查并用 `rebuild` 修复派生视图。
- `context_render.go` 确定性生成 L0 路由和决策 Markdown，预算紧张时减少 L0 明细。`context_check.go` 用 `countRulesTokens(..., "o200k_base")` 核算实际 L0，并检查结构、引用、重复资产、漂移、摘要和整个活跃目录的疑似凭据。`brief` 读取已生成的路由卡，`recall` 从结构化与 Markdown 切片、配置的常青目录和 ZIP 按需召回。
- `context_handoff.go` 在已有 Context 锁内校验并投影 v1 数据，用同一组字段生成 Markdown 和 JSON。可选的 `--live` 与 `change status` 共用 `statusRows`，只输出就绪和改动概况。导出不依赖派生视图，不写入第二份任务状态。设计见[交接摘要](2026-12-14-context-handoff.md)。
- `context_archive.go` 按成员名排序，以固定时间戳和成员权限写 ZIP。归档采用同目录暂存与无覆盖发布，复读并校验成员后才移走活跃区。若已发布 ZIP 但本机文件系统阻止后续清理，命令会报告归档或留存目录供恢复。`promote-candidates` 只提供证据筛选结果，常青文档由团队维护。
- `doctor` 报告 opt-in 及已启用工作树的路径、托管规则、skill 和存储健康；归档 reference 缺失时报 warn，旧项目可补装统一入口。`change close` 在业务释放前与写入关闭终态前检查未归档风险，单独由 `--allow-unarchived` 放行。上下文检查与释放状态转换使用 Context 锁，业务 cleanup 可以按需运行 Context 命令。
- Cobra 命令树统一校验、帮助及 zsh、bash、fish、PowerShell 补全，运行环境按调用传递 cwd、I/O 和取消上下文。子进程禁用 Git 终端口令提示，`--verbose` 的脱敏命令日志写 stderr。现有本机锁文件用 gofrs/flock，竞争时提示并可取消。
- CLI 通过 Cobra 实际选中的命令确定错误退出码。`rules check` 发现漂移时在 stdout 输出结果并返回 1，`rules` 下的参数或运行错误返回 2。补全从同一配置加载 profile 和模块选择。
- Lipgloss 与 Huh 提供表格和交互。选择和关闭确认只在输入、输出和错误流都是真实终端且 CI、JSON、no-input 模式均关闭时启用。脚本直接使用本次命令 I/O。
- `repo list --json` 和 `change status --json` 向控制面提供本机登记、业务仓分支与创建基线 SHA。`change list --json` 按分支名排序并提供 `rootExists`，`doctor --json` 报告本机环境、Agent Repo、登记与孤儿 Change 检查。根仓 Git 不追踪 `repos/` 链接内的业务改动；业务仓的 diff、提交、push、MR 均由各仓自身工具处理。

### npm / npx 分发与发布流水线

- `npm/aiw/` 维护主包装包 `@chlrc/aiw`（`package.json`、`bin/aiw`、`lib/resolve.js` 与 `node --test` 单测），仓库根目录保持纯净 Go 模块。
- 采用 `optionalDependencies` 平台二进制包模式（零 `postinstall`、零运行时依赖）：主包声明 `@chlrc/aiw-darwin-arm64`、`@chlrc/aiw-darwin-x64`、`@chlrc/aiw-linux-arm64`、`@chlrc/aiw-linux-x64` 精确版本；Go `CGO_ENABLED=0` 静态二进制在 Linux 上同时兼容 glibc 与 musl。
- `scripts/package-npm.mjs` 消费 `scripts/build-release.sh` 产出的 `dist/aiw-*`，同步版本并暂存全部 5 个包到 `dist/npm/`（支持 `--pack` 生成 `.tgz` 与 `manifest.json`）。
- `scripts/publish-npm.mjs` 严格按「先 4 个平台子包，后主包 `@chlrc/aiw`」顺序发布，支持 `--dry-run`、`--tag`、`--registry`、`--provenance` 与 `--ignore-existing`。
- `.github/workflows/ci.yml` 在 PR/`master` 上验证 Go 测试、vet、四平台交叉编译、npm 启动器单测，以及 `--ignore-scripts --offline` 本地 tarball 安装冒烟测试；`v*` tag 在创建 GitHub Release（`.tar.gz` + `checksums.txt`）后运行 `publish-npm` 任务，通过 npm Trusted Publishing 的 GitHub Actions OIDC 发布，需在各 npm 包配置对应的 Trusted Publisher。

### 文档组织

- 根目录提供 `README.md`（中文主文档）、`README.en.md`（英文概览）、`llms.txt`（AI 索引）、`AGENTS.md`、`CONTRIBUTING.md`、`CHANGELOG.md`、`SECURITY.md` 与 `LICENSE`（MIT）。
- `docs/README.md` 为总索引，`docs/guides/` 承载专题指南，`docs/reference/` 承载 CLI 与配置参考手册，`docs/2026-*.md` 为只读历史设计记录。

测试 fixture 使用临时仓库和独立 Git 全局配置，禁用提交签名与 fsmonitor，避免宿主配置影响验证。

## 重大变更的事前文档

改变产品边界、CLI 契约、持久化格式、仓库/worktree 生命周期、数据清理、失败恢复语义或发布/分发渠道，属于重大变更。开始实现前，先在 `docs/` 新建带日期的设计记录，写明当前行为、目标行为、受影响的命令与文件、兼容或迁移方式、数据安全边界以及验收方法。需要反映新的现行架构时，同时更新本文。设计记录须先于对应代码改动落地；实施中若决策变化，在文档中记录最终决策。已有日期的历史记录不回写，另建新记录承接变化。

常规修复或小幅文案调整可直接修改代码或文档，不需要额外设计记录。面向用户的行为变化在完成时同步更新 `README.md` 与对应 `docs/` 指南/参考文档。

## 每次变更的交接

每项变更实现并验证后、交付前更新仓库根目录的 `HANDOFF.md`，只保留当前活动的有效上下文：做了什么、为何这样做、验证结果、仍未完成或有风险的事项，以及下一位 Agent 需要继续的动作。不要把旧任务日志累计在 handoff 中；需要长期保留的过程记录写入新的带日期 `docs/` 文档。交接中区分已实现、已验证和未验证，且不得把本机安装或测试结果写成远端发布结果。
