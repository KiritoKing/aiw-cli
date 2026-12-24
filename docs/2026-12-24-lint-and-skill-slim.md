# AIW lint 与 Skill 收敛（2026-12-24）

## 现状与目标（v1.0.0）

PR #4 已建立四平台 npm optionalDependencies 分发。本次在该基线上准备 v1.0.0，新增零 LLM Agent Repo lint，将三个自动发现的 Skill 收敛为一个短入口，按需读取 references。托管块保留跨仓、上下文与关闭边界。既有业务 worktree、Context v1 数据和 CLI 行为继续兼容。Skill 发现及分发入口名称为 breaking change，见 [迁移指南](guides/agent-repo.md#v100-skill-迁移)。

## 契约与安全

- `aiw lint [--json] [--fix]` 从当前 Agent Repo 扫描本地普通文件，不执行配置、生命周期脚本、网络请求或模型调用。默认只读。退出码 0 为无 P0，1 为存在 P0，2 为无法完成扫描或修复。P1 为建议。
- P0 包含疑似凭据、主分支非空选择、AIW 托管块漂移或 AGENTS.md 超预算、嵌套 Skill、MCP 空凭据。全局规则托管槽位验证结构；源快照的内容漂移仍由规则工具检查。
- P1 包含版本锁、Context opt-in、活跃区与 HANDOFF 并存、逐仓 metadata.psm/runtime、OpenViking 配置及 source baseline、teardown/cleanup 裸 test、Skill 入口行数/token。默认 AGENTS.md 上限 2000 tokens，Skill 上限 40 行/1000 tokens；可用参数调整，均使用离线 o200k_base。
- 扫描范围为 Agent Repo 自身普通文件（包括未跟踪/忽略的上下文与配置），排除 Git 内部、AIW 的 repos、依赖与构建产物；不跟随符号链接。核心契约路径不可读时报告扫描失败。只报告相对路径、规则 ID、计数或固定提示，不输出凭据或原文。凭据检测覆盖文本及 JSON/YAML 结构化内容，二进制/压缩归档不解包；模式检测不能证明无任何类型的秘密。
- `--fix` 仅补齐或更新有效 AIW 托管块，验证整份输出预算、源配置与原文，保护非托管部分；其他问题须人工决定。结构损坏、其他 P0 或扫描失败时不写入。再次执行应无变动。
- 新安装只分发 aiw Skill，Context 仍 opt-in；旧 Skill 不自动删除或覆盖，已有项目可选择通过其 installer 迁移。旧规则功能兼容冻结。全局规则迁移至 sync-ai-context rules generate/check（沿用 --source --profile -o、check --fix），同一快照只能有一个写入者；双端验收并至少经历一个兼容版本后另行批准删除 aiw rules。
- 四平台子包及主包在正式发布前进行本地打包验证；下游 curl 安装迁移在正式发布后执行。

## 验收

覆盖每个 P0/P1 正反例、退出码、有效修复、幂等、凭据脱敏、恶意/并发文件变化保护与旧 Skill 兼容。执行 Go 全量测试、vet、四平台构建、npm wrapper 测试及本机离线安装。对旧新入口和托管块实测 o200k_base。PR CI 验证与正式发布是独立事项。

## 基线和度量

- GitHub 的默认分支为 master，master HEAD 与 PR #4 merge commit 均为 `1dd88aa1158dcd688821041d6f26dad3e5836c65`。PR 已于 2026-12-21T08:52:29Z 合并，Verify 于 08:52:48Z SUCCESS，Release 和 npm publish 均 SKIPPED。本候选的验证由独立 PR CI 承接。
- 以源码自带 tokenizer 的 o200k_base 对完整旧 SKILL.md（按原默认/opt-in 安装组合求和）、新入口和含首尾标记的托管块实测。

| 项目 | 旧 token | 新 token |
| --- | ---: | ---: |
| 默认 Skill 入口合计 | 1846 | 305 |
| 启用 Context 的 Skill 入口合计 | 2403 | 305 |
| AGENTS.md 默认托管块 | 238 | 153 |
| AGENTS.md Context 托管块 | 447 | 210 |

新 Skill 为 19 行。三个 references 分别为 732、1008、505 tokens，按任务读取。以上是自动加载入口与托管块，不含用户自有规则、项目业务 Skill 或外部上下文。复现时以 PR #4 合并版本为基线，分别读取三个旧 SKILL.md 与当前统一入口，使用项目内置的 o200k_base 编码统计完整内容；托管块包含首尾标记。

## Agent Repo 的 curl 安装替换

各 Agent Repo 独立采用相同的精确版本契约，在发布确认后执行。Node 18+ 环境可选择：

```bash
# 现有一次性 curl 下载后调用 aiw 的入口可替换为
npx --yes @chlrc/aiw@1.0.0 version
npx --yes @chlrc/aiw@1.0.0 lint --json

# 仓级固定安装（已有 Node/npm 的仓内执行一次并提交自己的 lockfile）
npm install --save-dev --save-exact @chlrc/aiw@1.0.0
# 工作区 setup/CI 以后执行
npm ci --ignore-scripts
./node_modules/.bin/aiw version
./node_modules/.bin/aiw lint --json
# 其他 aiw 子命令继续使用相同本地入口。
```

各仓均需分别确认 Node、现有包管理器、lockfile、setup/teardown 路径和调用者是否依赖 `AIW_BIN_DIR`。已有 pnpm/yarn 仓使用原包管理器的等价锁版命令。没有 Node 的环境保留校验 SHA-256 的版本化 curl bootstrap；回退时恢复各仓原调用入口和对应版本锁。仅在包实际可从各仓已用 registry 获取、各仓安装和命令冒烟均通过后，再评估废弃旧 curl 入口和旧工具链锁。该迁移与全局规则迁移分别验收。
