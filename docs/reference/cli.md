# CLI 命令参考

本文档列出 AIW 的全部命令、全局标志、退出码与补全配置，严格对应当前 Go CLI 实现。

## 全局标志

所有命令共享以下持久化标志：

| 标志 | 说明 |
| --- | --- |
| `-C, --cwd <dir>` | 指定命令运行目录（等价于先进入该目录） |
| `--no-input` | 禁用交互式提示（设置 `CI`、使用 `--json` 或重定向标准流时也会自动禁用） |
| `--no-color` | 禁用终端颜色（设置 `NO_COLOR`、`TERM=dumb` 或非 TTY 时也会自动禁用） |
| `--verbose` | 将脱敏后的 Git 命令与耗时输出到 `stderr` |
| `-v, --version` | 输出当前二进制版本（等价于 `aiw version`） |
| `-h, --help` | 输出命令帮助 |

## 基础与诊断命令

| 命令 | 说明 |
| --- | --- |
| `aiw version` | 输出当前版本号（发布构建为 `vX.Y.Z`，未注入版本的本地构建为 `dev`） |
| `aiw doctor [--json]` | 检查 AIW、writable `AIW_HOME`、Git、Node/npx，以及当前 Agent Repo 的配置、`/repos/` 忽略、托管 `AGENTS.md`、Context、bare store 与孤儿 Change。存在 `fail` 检查项时返回非零退出码 |
| `aiw completion <zsh\|bash\|fish\|powershell>` | 生成对应 Shell 的动态补全脚本 |

### Agent Repo 静态 lint

`aiw lint [--json] [--fix] [--agents-max-tokens 2000] [--skill-max-lines 40] [--skill-max-tokens 1000]` 检查当前 Agent Repo，默认只读。使用内置 o200k_base，不执行脚本或网络请求。

- P0: 疑似凭据、main/master/配置 base 的非空 Change 选择、AGENTS AIW 托管块漂移/超预算或全局托管槽位结构异常、嵌套 Skill、MCP 空凭据。
- P1: AIW 版本锁缺失/落后、context.enabled 未开启、HANDOFF 与活跃 Context 并存、逐仓 metadata.psm/runtime 缺失、OpenViking 配置/源基线缺失、teardown/cleanup 裸 test、Skill 入口预算。
- 扫描本地普通文件及未跟踪配置/上下文，排除 Git 内部、repos、node_modules、vendor、dist、build、.cache；不跟随软链。凭据检测基于确定性文本及 JSON/YAML 模式，二进制或压缩归档不解包，扫描结果不包含匹配文本。
- JSON 输出 `{findings, fixed, p0, p1, incomplete, encoding, agentsTokens}`，每项包含 id、severity、path、message，支持修复时提供 fixable。退出码 0 为没有 P0（P1 允许通过），1 为 P0，2 为扫描或修复未完成。
- 显式 `--fix` 只补齐/更新合法 AIW 托管块，保留用户规则、文件权限，验证修复后的预算并复核原文。存在其他 P0、扫描错误或 malformed marker 时保留原文。全局规则内容漂移由选定的规则生成工具检查。

### Shell Tab 补全配置

补全会动态读取当前 `aiw.yaml`（仓库名与基线）、本机 Change 索引（分支名）、`rules/config.yaml`（Profile 与片段）及 Context 切片：

```bash
# zsh（Oh My Zsh 示例）
aiw completion zsh > ~/.oh-my-zsh/custom/completions/_aiw
# 若使用缓存式 compinit，在 ~/.zshrc 的 compinit / Oh My Zsh 加载后加入：
# autoload -Uz _aiw && compdef _aiw aiw

# bash
source <(aiw completion bash)
```

## Agent Repo 管理命令

| 命令 | 标志 | 说明 |
| --- | --- | --- |
| `aiw init <agent-repo-path>` | `--skip-skills`, `--with-context` | 在新空目录 `git init` 或接入已有 Git 仓库；生成 `aiw.yaml`、`/repos/` `.gitignore`、`AGENTS.md` 托管块、`.aiw/aiw-toolchain.env`、`.aiw/bootstrap-aiw.sh`、`aiw.code-workspace`，并安装内置/社区 Skills |
| `aiw agents sync` | — | 仅更新 `AGENTS.md` 中 `<!-- aiw:start -->` / `<!-- aiw:end -->` 托管区块，保留区块外全部内容 |
| `aiw workspace sync` | — | 根据当前 `aiw.yaml` 整份覆盖生成根目录 `aiw.code-workspace`（忽略 `vscode.autoSync: false`），并写入本机 Git `info/exclude` |

## 业务仓库登记命令（`aiw repo`）

| 命令 | 标志 | 说明 |
| --- | --- | --- |
| `aiw repo list` | `--json` | 列出 `aiw.yaml` 声明的全部仓库、基线、脱敏 remote、`metadata` 及本机登记状态（`source` / `store`） |
| `aiw repo register <name>` | `--source <dir>`（必填） | 校验本地 checkout 的 `origin` 与配置一致，并在 `AIW_HOME` 创建独立 bare store（不修改原 checkout） |
| `aiw repo scan <dir>` | — | 递归扫描目录自动登记匹配的已声明仓库，遇到 `.git` 停止深入，拒绝歧义匹配 |
| `aiw repo sync [name]` | — | 显式从远端 `fetch` 已登记仓库的配置基线到 bare store（缺省同步全部） |

## Change 生命周期命令（`aiw change`）

> 所有 `aiw change *` 命令均受 `AIW_LIFECYCLE_ACTIVE=1` 保护，禁止在 `setup` / `cleanup` 钩子内递归调用。

| 命令 | 标志 | 说明 |
| --- | --- | --- |
| `aiw change select` | `--repo <name>`（可重复） | 写入并自动提交 `.aiw/change.yaml`；TTY 下不带 `--repo` 会打开交互多选器 |
| `aiw change add-repo <name>` | — | 向 `.aiw/change.yaml` 追加单个仓库并自动提交 |
| `aiw change remove-repo <name>` | — | 从 `.aiw/change.yaml` 移除单个仓库并自动提交 |
| `aiw change materialize` | — | 协调业务 worktree 与 `repos/` 软链、同步 `aiw.code-workspace`，移出仓先执行 `cleanup` 后释放，并逐仓执行已选仓库 `setup` |
| `aiw change repair` | — | 中断后恢复业务 worktree 与 `repos/` 软链（不自动重放生命周期脚本） |
| `aiw change status` | `--json` | 汇总根仓与已挂载业务仓的 `git`（`head`/`branch`/`dirty`/`changedFiles`/`upstream`/`ahead`/`behind`）、`baseSha`、`drift`、`phase`、`ready`、`setup`、`cleanup` |
| `aiw change setup [name]` | — | 续跑待执行/失败仓库的 `setup`，或显式重跑指定单个仓库 |
| `aiw change cleanup <name>` | — | 显式对已挂载或已移除配置的指定仓库运行 `cleanup` |
| `aiw change close` | `--allow-unpushed`, `--discard-changes`, `--allow-unarchived` | 校验远端分支、本地改动与活跃 Context 归档状态，逐仓执行 `cleanup` 后释放业务 worktree 与软链（保留分支与根 worktree） |
| `aiw change list` | `--json` | 按分支名排序列出当前项目在本机登记的 Change，标记根路径是否仍存在（`rootExists`） |
| `aiw change path <branch>` | — | 输出指定分支对应的控制面根 worktree 路径 |
| `aiw change open <branch>` | — | 返回现有控制面根 worktree 路径（与 `path` 相同语义） |

## Change Context 命令（`aiw context`，可选）

> 所有 `context` 子命令支持持久化 `--json` 标志。除 `context enable` 外，均要求 `aiw.yaml` 已开启 `context.enabled: true`。

| 命令 | 关键标志 | 说明 |
| --- | --- | --- |
| `aiw context enable` | `--skip-skills` | 开启 `context.enabled: true`、同步 `AGENTS.md` 并安装统一 `aiw` Skill（含会话归档 reference） |
| `aiw context init` | `--title`, `--goal`, `--stage`, `--focus` | 初始化或补齐 `.aiw/context/` 目录与派生视图 |
| `aiw context brief` | `--live` | 读取 L0 路由卡（`--live` 附加选中业务仓实时 Git 分支/HEAD/dirty 状态） |
| `aiw context handoff` | `--next <action>`, `--live` | 从活跃 v1 上下文向 stdout 导出只读 Markdown（或 `--json`）交接摘要，含目标、需求、各仓摘要、未解决事项、生效决策及 `report`/`pipeline`/`mr` 验证依据；`--live` 附加根仓与业务仓就绪/改动统计，不写回状态 |
| `aiw context recall` | `--repo`, `--topic`, `--kind`, `--decisions <active\|superseded\|all>`, `--open-items[=active\|all]`, `--requirements`, `--query`, `--include-docs`（默认 `true`）, `--include-archive`, `--archives`, `--archive <id>`, `--file <member>`, `--history`, `--limit`（默认 `15`） | 按需召回单仓切片、专题、资产、决策、开放事项、需求、时间线、常青文档或历史 ZIP 归档 |
| `aiw context record <kind>` | 通用：`--actor`, `--harness`；子命令见下表 | 按 ID 幂等写入结构化记录（资产按 URL 去重）并追加时间线事件 |
| `aiw context rebuild` | — | 从结构化真值确定性重建 `index.md` 与 `decisions.md` |
| `aiw context check` | `--max-tokens`, `--max-bytes` | 离线核算 `o200k_base` L0 Token/字节预算、摘要长度、视图漂移、选仓覆盖与凭据扫描 |
| `aiw context promote-candidates` | — | 按严格 default-deny 规则筛选可反哺至 `docsDirs` 的候选决策 |
| `aiw context archive` | `--id <YYYY-MM-slug>`, `--outcome`, `--promoted`, `--force` | 校验并生成确定性不可变 ZIP 归档，复读验证通过后清空活跃区（`--force` 不可绕过安全检查） |

`aiw context record` 子命令字段：

- `meta`: `--title`, `--goal`, `--stage`, `--focus`
- `requirement`: `--id`, `--title`, `--detail`, `--status`, `--scope`
- `open-item`: `--id`, `--title`, `--detail`, `--status`, `--scope`
- `asset`: `--id`, `--kind`, `--title`, `--url`, `--scope`, `--status`, `--rev`, `--summary`, `--tags`
- `decision`: `--id`, `--date`, `--status`, `--title`, `--decision`, `--rationale`, `--scope`, `--supersedes`, `--durability`, `--source-url`（可重复）
- `repo`: `--name`, `--role`, `--branch`, `--target-branch`, `--status`, `--summary`, `--mr-url`, `--dev-task-url`, `--append-note`, `--external` / `--no-external`
- `topic`: `--slug`, `--title`, `--summary`, `--body`, `--body-file`
- `note`: `--ref`, `--summary`

## 全局规则命令（`aiw rules`，冻结兼容）

迁移使用 `sync-ai-context rules generate/check --source ... --profile ... -o ...` 和 `check --fix`；同一快照只使用一个写入者。旧命令持续兼容至双端验收且至少一个兼容版本后另批删除。

| 命令 | 标志 | 说明 |
| --- | --- | --- |
| `aiw rules generate` | `--source <dir>`, `--profile <name>`, `--sections <csv\|*>`, `-o/--output <file>`, `--placement <head\|tail>`, `--max-tokens <n>`, `--tokenizer <o200k_base\|cl100k_base>`, `--json` | 按 Profile 组装片段并原子写入目标快照（保留槽位外字节，透写有效软链） |
| `aiw rules check` | 同上，额外支持 `--fix` | 只读检测漂移与 Token 预算；传 `--fix` 时原地修复漂移 |

## 退出码汇总

| 命令范围 | 退出码 | 含义 |
| --- | --- | --- |
| 常规命令 | `0` | 执行成功 |
| 常规命令 | `1` | 参数错误、校验失败、门禁阻止或运行时错误 |
| `aiw rules check` | `0` | 无漂移且在 Token 预算内（或 `--fix` 修复成功） |
| `aiw rules check` | `1` | 只读检查检测到快照缺失或漂移（结果仍打印在 stdout） |
| `aiw rules *` | `2` | 参数错误、配置/标记损坏、超 Token 预算或写入失败 |
