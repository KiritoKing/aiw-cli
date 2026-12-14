# AIW

AIW 是一个 Go CLI，用于把多个业务仓库的 Git worktree 组装到 **Agent Repo 的现有 worktree** 中。Agent Repo 保存团队自行维护的跨仓上下文、规范和流程；Codex App、Paseo 或其他控制面负责创建 Agent Repo worktree 和运行 Agent。AIW 负责业务仓登记、选择、物化、状态和释放，也可在 Change worktree 中管理团队显式开启的上下文。

## 工作模型

```text
Agent Repo（持久 Git 仓库，含 aiw.yaml）
  └─ Change worktree（由上层控制面创建）
       ├─ .aiw/change.yaml（Propose 阶段确定业务仓范围）
       ├─ aiw.code-workspace（自动生成的 VS Code 多仓工作区）
       └─ repos/
            ├─ web -> AIW 管理的 web worktree
            └─ api -> AIW 管理的 api worktree
```

AIW 不创建或删除 Agent Repo 的 Change worktree，不启动 Agent，不执行 OpenSpec 命令，也不管理终端面板、提交业务代码、合并分支或发布。业务仓 worktree 位于本机 AIW 数据目录；`repos/` 只有符号链接，不进入 Agent Repo 的 Git 历史。

## 安装与依赖

需要 Go 1.22+ 和 Git。开发仓库中运行：

```bash
go run ./cmd/aiw --help
go build -buildvcs=false -o ./build/aiw ./cmd/aiw
```

源码发布后可运行 `go install github.com/KiritoKing/aiw-cli/cmd/aiw@latest`。`scripts/build-release.sh` 在本地生成 macOS/Linux 的 arm64、amd64 二进制；脚本只构建，不上传。GitHub Actions 会在 PR 和 `master` 上验证、构建四个平台二进制，并在推送 `v*` tag 后把带版本的压缩包和 `checksums.txt` 发布到同名 GitHub Release。干净开发容器应从团队镜像的制品库下载仓库锁定版本，并校验 SHA-256，不应依赖 `latest` 或 `curl | sh`。`aiw version`、`aiw --version` 和 `aiw -v` 输出当前二进制版本；本地未注入版本的构建为 `dev`。旧 npm 包的命令面不再由此仓库维护。

默认本机数据目录是 `~/.local/share/aiw`，可用 `AIW_HOME` 覆盖。Git 命令默认从 `PATH` 解析，可用 `AIW_GIT` 指定可执行文件。Git 运行时禁用终端口令提示，使用现有 Git 凭据或 SSH 配置。

命令可用 `-C <dir>` 或 `--cwd <dir>` 指定运行目录，`--verbose` 将脱敏的 Git 命令和耗时写入 stderr。`--no-input` 禁用 CLI 交互，设置 CI、使用 JSON 或将任一 I/O 流重定向也会禁用交互。`--no-color`、`NO_COLOR`、`TERM=dumb` 或非终端输出会禁用颜色。

### Shell Tab 补全

`aiw completion zsh|bash|fish|powershell` 生成对应的 shell 补全脚本。补全根据当前 `aiw.yaml` 提供仓库名、基线和描述，并为 `change path` 和 `change open` 提供当前项目登记的分支。在 zsh 中，将脚本放进 `fpath` 中已配置的补全目录，再打开新终端。例如使用 Oh My Zsh 默认目录时：

```bash
aiw completion zsh > ~/.oh-my-zsh/custom/completions/_aiw
```

如果 zsh 使用缓存式 `compinit`，在 `~/.zshrc` 的 `compinit` 或 Oh My Zsh 加载之后加上：

```zsh
autoload -Uz _aiw
compdef _aiw aiw
```

在 bash 中，加载 bash-completion 后执行 `source <(aiw completion bash)`，或将该命令加到 `~/.bashrc`。

## 同步分板块 AGENTS.md

`aiw rules generate` 将规则模块合成为快照，`aiw rules check` 只读检查快照漂移和 Token 预算。两者均可在普通目录运行，无需 `aiw.yaml`、`AIW_HOME`、Git 或 Node.js。以下命令从规则仓根目录读取配置。

```bash
aiw -C ~/rule-repo rules generate --profile codex -o rules/generated/codex/AGENTS.md
aiw -C ~/rule-repo rules check --profile codex -o rules/generated/codex/AGENTS.md --json
aiw -C ~/rule-repo rules check --profile codex -o rules/generated/codex/AGENTS.md --fix
```

`--source` 缺省为运行目录，也可指向含 `rules/config.yaml` 的仓库或直接含 `config.yaml` 的目录。`-o` / `--output` 缺省为运行目录下的 `AGENTS.md`，相对路径以 `-C` / `--cwd` 生效后的目录解析。

```yaml
version: 1
defaults:
  profile: default
  placement: tail
  max_tokens: 2000
  tokenizer: o200k_base
profiles:
  default:
    sections: ["*"]
  codex:
    sections: [shared, codex]
```

将各模块写为与 `config.yaml` 同级的 `sections/<id>.md`。显式 `sections` 列表决定顺序，省略或写 `["*"]` 时按模块名排序。`--sections shared,codex` 在所选 profile 内筛选并保留配置顺序。Tab 补全根据 `--source` 提供 profile，根据 profile 提供可选模块。

已有托管块原位更新，块外字节保留。`--placement head|tail` 决定新增块的位置。`--max-tokens` 和 `--tokenizer o200k_base|cl100k_base` 覆盖配置值，使用内置词表离线统计完整快照。格式损坏或超预算时拒绝写入。输出为有效软链时更新其常规文件目标并保留软链和权限。

退出码 0 表示检查通过、生成或修复成功。只读 `check` 遇到漂移或快照缺失时在 stdout 输出结果并返回 1。参数、输入、预算或写入错误返回 2。`--json` 输出 `status`、`profile`、`sections`、`placement`、`output`、`resolvedOutput`、`tokenizer`、`tokens`、`maxTokens`、`drift` 和 `updated`。`drift` 表示执行前存在漂移，`updated` 表示本次已写入。

## 初始化固定 Agent Repo

```bash
aiw init ~/agent-repos/account-stack
```

`init` 只在显式指定的新空目录执行 `git init`，或接入已存在的 Git 仓库；它不会在非空的普通目录自动初始化 Git。命令生成 `aiw.yaml`、忽略 `/repos/` 的规则，并在 `AGENTS.md` 中写入 `<!-- aiw:start -->` / `<!-- aiw:end -->` 托管区块。区块说明多仓 Git 协作规则；用户自己的规则写在区块外。随后由你编辑并提交这些文件。
通过符号链接访问仓库也可以初始化，例如 macOS 的 `/tmp` 与 `/private/tmp`；AIW 会按真实路径核对 Git 根目录。

`init` 默认运行社区 `npx skills add`，从 [AIW 公开仓库](https://github.com/KiritoKing/aiw-cli)把 `aiw-init` 和 `aiw-reference` 安装到项目 `.agents/skills`。它使用项目级、非交互和复制安装；社区工具可能同时生成 `skills-lock.json`。缺少 Node 或 npx 时，Go 二进制使用构建时内置的两份 skill 兜底；已有不同内容的同名文件不会被覆盖。若 Node 可用但安装失败，`init` 会报告错误并保留已生成的 Agent Repo 文件，方便单独处理安装。安装其他工具或使用自定义分发方式时运行 `aiw init <path> --skip-skills`。已有 Agent Repo 可运行 `aiw agents sync`，只覆盖标记区块内的内容；标记损坏或 `AGENTS.md` 是符号链接时会拒绝写入。skill 的后续更新使用社区工具或自己的安装器，AIW 不维护更新器。

初始化还会生成 `.aiw/aiw-toolchain.env` 与可执行的 `.aiw/bootstrap-aiw.sh`。前者必须作为 Agent Repo 配置提交：发布版 `aiw init` 会写入创建者的精确版本；把 `AIW_ARTIFACT_BASE_URL` 改为团队制品目录，并从同一 Release 的 `checksums.txt` 填入当前平台的四个 SHA-256。开发版会写入 `AIW_VERSION="dev"`，不能用于下载。脚本会在下载前拒绝空地址、空校验和或 `dev`，仅接受 HTTPS，校验归档并用 `aiw version` 回读。容器 bootstrap 可执行：`export PATH="$(./.aiw/bootstrap-aiw.sh):$PATH"`；也可以通过 `AIW_BIN_DIR` 指定临时安装目录。已有同名锁文件或脚本时，`init` 拒绝覆盖。

> 当前公开仓库的 skills 尚未发布本版 Go 工作流内容。AIW 会核对安装内容的工作流标记，发现旧版时让 `init` 报错；已生成的 Agent Repo 文件与社区工具写入的 skill 文件会保留，需检查后用自己的安装器替换。本地开发可用 `--skip-skills`，或在隔离项目中自行从当前源码安装。

```yaml
version: 1
name: account-stack
base: main
repos:
  web:
    remote: git@github.com:example/web.git
    base: main
    metadata:
      description: Customer web application
      tags: [frontend]
    setup:
      command: ./scripts/aiw-setup.sh
      args: []
    cleanup:
      command: ./scripts/aiw-cleanup.sh
      args: []
  api:
    remote: git@github.com:example/api.git
    base: main
```

`aiw.yaml` 描述固定可用的仓库集合，不包含个人路径。`base` 是 Agent Repo 的基线分支；每个业务仓也有自己的基线分支。
每仓可选的 `metadata` 是项目自定义信息，例如职责、标签或服务标识。AIW 不用它决定物化和生命周期行为；它会随 `repo list --json` 返回，故不要在其中放密钥或本机路径。仓库 ID 是 `repos` 下的键，业务 worktree 链接路径固定为 `repos/<name>`；不需要再维护第二份带 ID、remote、base 的清单。
每仓的 `setup`、`cleanup` 可选，命令及参数读取 **当前 Change 工作区** 的 `aiw.yaml`，未提交的修改也会生效。执行前请核对该文件及脚本来源。业务基线的修改用于新创建的 worktree，已有 worktree 保留创建时的基线 SHA。未知 YAML 字段会报错，`metadata` 可自由扩展。HTTP(S) remote 不能携带用户名或令牌，SSH 用户名可正常使用。命令在对应业务仓 worktree 内直接执行，不经过 shell；相对脚本路径相对该业务仓。执行时提供 `AIW_CHANGE_ROOT`、`AIW_CHANGE_BRANCH`、`AIW_REPO_NAME`、`AIW_REPO_PATH` 和 `AIW_LIFECYCLE_ACTION` 环境变量。脚本应支持重试；逐仓脚本不可递归调用 AIW Change 命令。

根仓的 SDD 或知识初始化由团队自己的提示词、Agent 和工具完成：它可以整理跨仓职责、候选仓库和需求上下文，再在本次 Change 的方案中确定要物化的仓库。`aiw.yaml` 仍只列可物化仓库；AIW 不要求 OpenSpec，也不替团队生成业务知识。

## Change Context（可选）

Change Context 在同一 Change worktree 内为不同会话和 Harness 保留需求、决策、资产、阻塞与分仓演进记录。新建 Agent Repo 可用 `aiw init <path> --with-context`。已有项目运行 `aiw context enable` 更新 `aiw.yaml` 和 AIW 托管的 `AGENTS.md`，并安装 `aiw-context`。使用自管 skill 时可加 `--skip-skills`。也可手动设置 `context.enabled: true` 后运行 `aiw agents sync`，再安排 skill 安装。

```yaml
context:
  enabled: true
  indexMaxTokens: 1000
  indexMaxBytes: 4800
  repoSummaryMaxRunes: 80
  docsDirs: [docs]
  archiveDir: .aiw/archive
  closeGate: true
```

这些是开启时的默认值，预算使用非负整数，路径相对 Agent Repo 根目录。仓库路径不得越界，归档目录不能落入活跃上下文或 Git 元数据目录。未设置 `enabled` 时使用原有多仓工作流。

```bash
aiw context init --title "Account flow" --goal "Align web and API"
aiw context brief --live
aiw context record requirement --id REQ-001 --title "Confirm the API contract"
aiw context record decision --title "Use the shared callback" --decision "Web calls the API callback" \
  --scope web,api --rationale "Verified against the interface spec" --source-url https://example.org/spec
aiw context record repo --name web --summary "Integration ready" --append-note "Contract suite passed"
aiw context record topic --slug schema --title "Interface schema" --body-file ./schema-notes.md
aiw context recall --repo web --decisions active --open-items --requirements
aiw context recall --query callback --include-docs=false
aiw context check
```

会话先读 `aiw context brief` 或 `.aiw/context/index.md`，再通过 `recall` 读取单仓、专题或其他所需片段。`--live` 回读选中业务 worktree 的实际 Git 分支、HEAD 和 dirty 状态。`recall --query` 默认同时搜索配置的 Markdown 文档，返回命中位置和摘要。用 `--kind doc,mr`、`--decisions active|superseded|all`、`--open-items[=active|all]` 或 `--history --limit 10` 精确召回。所有 Context 子命令支持 `--json`。

结构化记录按 ID 更新，资产还按 URL 去重。决策默认 `change_only`，可用 `--supersedes DEC-001` 建立双向替代关系。用 `--actor` 和 `--harness` 记录来源。`check` 离线核算 `o200k_base` Token 与字节预算、单仓摘要、视图漂移和敏感内容，选仓缺记录时给出告警。Python 过渡版 schema v1 可原地接续。启用后运行 `aiw context init` 补齐目录和重建视图，使用 `check` 定位旧摘要等超限数据，原有明细可留在仓库切片里。

```bash
aiw context promote-candidates
aiw context archive --id 2026-11-account-flow --outcome "Web and API validated" --promoted "docs/callback.md"
aiw context recall --archives
aiw context recall --archive 2026-11-account-flow --file topics/schema.md
aiw context recall --query callback --include-archive
```

反哺筛选只输出生效且有依据的长期决策，或同时提供依据、可复查来源的跨仓决策。将可复用的跨仓拓扑变更以决策记录。评审确认后由团队更新 `docsDirs`。归档生成一个确定性 ZIP，冻结交付结果、决策、反哺记录和原始文件。ZIP 通过可读性验证后才清空活跃区，同名 ZIP 拒绝覆盖。`--force` 只允许跳过非安全检查失败。显式读取归档成员支持 UTF-8 文本和 8 MiB 单成员读取上限。归档保存在当前 Change worktree，由团队在控制面删除工作树之前保留。

### 交接进行中的 Change

在已初始化的 Change Context 中，用现有记录生成一份只读摘要。把验收条件写入需求详情，把需要接手的动作或待确认的问题记为开放事项。验证结果可用报告、流水线或 MR 资产记录。

```bash
aiw context record open-item --id TODO-001 --title "Check retry behavior" --detail "Verify a repeated submission creates one order"
aiw context record asset --kind report --title "Contract tests" --summary "12 passed. Retry test pending."
aiw context handoff --next "Run the retry test before review"
aiw context handoff --live --json
```

默认向标准输出写 Markdown。摘要含目标、阶段、焦点、记录时间、需求及详情、各仓进度、生效决策、未解决事项和 `report`、`pipeline`、`mr` 资产摘要。`--json` 返回同一组信息，空集合为 `[]`。用 `--next` 添加仅在这次导出中出现的建议。导出不更新进度，不创建交接文件，也不发送内容。

`--live` 要求当前分支与记录的 Change 一致，按 `aiw change status` 追加根仓是否已就绪、有无改动，以及状态中已挂入的业务仓总数、就绪数和有改动数。就绪只表示工作区准备情况。交接摘要不包含专用链接字段、工作树路径或时间线。自由文本仍可能含有敏感项目细节，分享前请核实受众和内容。

接手后重新核对授权、分支与当前状态。用 `aiw context recall --requirements --open-items --decisions active` 和 `aiw context recall --kind report,pipeline,mr` 按 ID 复核来源。旧版客户端可将这些查询与 `aiw context brief --live` 配合使用。

## VS Code 多仓工作区

`init`、`change materialize` 和 `change repair` 的物化协调流程默认在当前 Agent Repo 根目录生成或更新 `aiw.code-workspace`，方便同时阅览根仓和业务仓。文件包含根仓 `.`，以及当前 `aiw.yaml` 中全部业务仓的 `repos/<name>` 相对路径，按仓库名排序。它不按 `.aiw/change.yaml` 筛选；未物化的业务仓仍有目录项，实际代码需要先物化。

修改 `aiw.yaml` 后，可在 Agent Repo 根目录或其子目录手动同步；主分支和 Change worktree 都可使用：

```bash
aiw workspace sync
```

随后在 VS Code 打开生成的文件，或在 Agent Repo 根目录执行 `code aiw.code-workspace`。

自动同步默认开启，无需修改旧配置。要关闭自动更新，在 `aiw.yaml` 中加入：

```yaml
vscode:
  autoSync: false
```

关闭后保留已有文件，显式执行 `aiw workspace sync` 仍会更新。每次同步都整份覆盖固定的 `aiw.code-workspace`，包括移除旧目录项和自定义 settings/tasks；要自行维护编辑器设置，请使用其他名称的 workspace 文件。目标为符号链接或非普通文件时拒绝覆盖。

生成文件通过 Agent Repo 的本机 Git `info/exclude` 忽略，已有排除规则会保留，已提交的 `.gitignore` 不变；已经被 Git 跟踪的同名文件仍由 Git 跟踪。生成不需要 VS Code、业务仓登记或 Change 选择清单，也不会自动打开编辑器、创建业务仓或监听配置变化。自动同步失败时命令会报错，修复目标路径后可重试，或关闭自动同步。

## 登记已有业务仓

```bash
cd ~/agent-repos/account-stack
aiw repo register web --source ~/Code/web
aiw repo scan ~/Code
aiw repo list
aiw repo list --json
aiw repo sync web
```

`register` 校验本地 checkout 的 `origin` 与清单 remote，再从它建立独立的 bare Git store。`scan` 递归查找已有仓库，遇到 `.git` 就停止扫描其子目录；同一 remote 匹配多个 checkout 时拒绝自动选择。原 checkout 不会被修改。`sync` 是显式网络 fetch；Change 物化不会隐式 fetch，也不会自动克隆缺失仓库。
`scan` 只匹配 `aiw.yaml` 已声明的仓库，不会修改该文件。如果 `repos: {}`，先填入各仓的 `remote` 和 `base`；空清单会返回明确错误，其他零匹配情况也会报告。
`repo list --json` 按仓库名返回 `name`、`remote`、`base`、`registered`，配置了 `metadata` 时也返回该对象；已登记仓库还包含本机 `source` 与 `store` 路径。remote URL 中的凭据会脱敏。命令只读取配置和本机登记表。

## 接入任意控制面

1. 在控制面中把 Agent Repo 作为 Project，并由控制面创建 Change worktree。该 worktree 刚创建时只有 Agent Repo 文件，没有业务仓。
2. 在 Propose 或等价方案阶段，由 OpenSpec、其他流程或人工在该 worktree 写入 `.aiw/change.yaml`：

   ```yaml
   version: 1
   repos:
     - web
     - api
   ```

3. 在任务分发前，由 Agent 从该 worktree 执行 `aiw change materialize`。AIW 为选中的仓库创建与 Agent Repo 当前分支**同名**的业务分支和 worktree，挂到 `repos/`，再逐仓执行 setup。全部成功后命令才返回就绪；AIW 不分发任务。
4. 执行中若发现仓库范围有误，修改 `.aiw/change.yaml` 并再次运行 `aiw change materialize`。每次物化都会重跑全部已选仓库的 setup。移出清单的仓库先执行 cleanup，再释放 worktree；有本地改动的仓库不会被静默删除。

`.aiw/change.yaml` 是控制面中立的输入文件。AIW 不解析 OpenSpec 的 proposal、design 或 tasks；这些流程自行决定何时生成、修改和提交选择清单。也可使用 `aiw change select --repo web --repo api`、`add-repo`、`remove-repo` 修改清单。在交互式终端中，可直接运行 `aiw change select` 勾选仓库，初始勾选来自当前选择清单。脚本和 Agent 调用需提供 `--repo`。AIW 只对自己修改的清单自动提交。已有同名业务分支若不属于当前登记的 Change，会报冲突。

常用只读命令：

```bash
aiw change status --json
aiw change list --json
aiw change path feat/example
aiw doctor --json
```

`change status` 汇总根仓与已挂入业务仓的 HEAD、分支、改动及 setup/cleanup 状态；JSON 中根仓的 `ready` 表示能否分发任务，业务仓的 `baseSha` 是创建 worktree 时保存的基线提交。setup 失败会保留 worktree 和链接，并使 Change 未就绪；修复环境后用 `aiw change setup` 续跑待执行或失败的仓库，或用 `aiw change setup <name>` 重跑指定仓库。仓库移出清单但仍有本地文件时，自动物化会先阻止释放；可检查文件后显式运行 `aiw change cleanup <name>`，再重试物化。`change open` 只返回控制面现有 worktree 路径。中断后 `aiw change repair` 恢复 worktree 和链接，不自动重放脚本；执行中的脚本结果未知，显式重试可能重复副作用。

`change list` 按分支名排序，根目录缺失的 Change 显示为 `stale`，JSON 中对应 `rootExists: false`。`doctor [--json]` 检查 AIW/Git、AIW_HOME、Node/npx、项目 YAML、`/repos/` 忽略规则、AGENTS.md 托管区块、bare store 以及根目录缺失但仍有业务 worktree 的 Change。Node/npx 缺失和孤儿 Change 分别记录为信息和告警。失败检查返回非零退出码，`--json` 仍会输出完整报告。

根仓的 `git status` 和 `git diff` 不包含 `repos/` 链接内的业务改动。控制面可按需把具体业务仓路径作为本地工作区打开；也可直接运行 `git -C repos/<name> status` 和 `git -C repos/<name> diff`。各业务仓分别测试、提交、推送和创建 MR，根仓的 SDD 或交接记录可以汇总各仓提交 SHA、MR 链接及验证结果。AIW 只提供路径与状态，不执行代码交付。

## 释放业务 worktree

```bash
aiw change close
```

上层控制面的 cleanup script 调用 `aiw change close`，成功后才删除根 worktree。`close` 逐一读取 Agent Repo 和业务仓远端同名分支 SHA。远端不存在、不可达或与本地 HEAD 不一致时，会展示原因并要求再次确认。将被删除的业务 worktree 若含未提交、未跟踪或忽略文件，会单独列出并再次确认。交互终端查看风险汇总并输入分支名确认。无交互环境按风险分别提供 `--allow-unpushed` 和 `--discard-changes`。AIW 逐仓执行 cleanup 后重新检查远端分支和待丢弃内容，才释放业务 worktree；cleanup 失败时保留 worktree，可运行 `aiw change cleanup <name>` 续跑。关闭保留所有分支及根 worktree；若关闭失败，控制面不得删除根 worktree。 启用 Context 且 `closeGate` 开启时，活跃的 `.aiw/context/state.json` 同样阻止关闭，需要先归档、在终端确认，或显式使用 `--allow-unarchived`。已从 `aiw.yaml` 删除的仓库仍可显式 cleanup 或随 Change 关闭。若通过重新物化缩减范围，先从 `.aiw/change.yaml` 移除该仓。释放优先使用状态中登记的 Store；脚本优先读当前配置，已删仓回退到记录的 cleanup。对缺少记录的旧状态，依次从 HEAD、`origin/<base>` 和本地基线恢复历史定义。

## 开发验证

```bash
go test -race -timeout 5m ./...
go vet ./...
scripts/build-release.sh
```

集成测试使用临时 Git 仓库，不访问真实业务仓。若系统 `git` 启动被 Xcode 许可状态阻断，可以给测试指定已安装的 Git，例如 `AIW_GIT=/Library/Developer/CommandLineTools/usr/bin/git go test ./...`。
