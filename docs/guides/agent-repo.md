# Agent Repo 组织与 Change Context

Agent Repo 是按**业务语义**聚合一组关联代码仓的持久 Git 仓库（例如 `account-stack`、`payment-core`、`checkout-domain`）。它本身**不包含任何业务代码、Git submodule 或 subtree**，而是作为团队跨仓研发的「AI 上下文中心」。

## Agent Repo 的标准组织结构

```text
account-stack/                         # 业务域 Agent Repo（持久 Git 仓库）
├── aiw.yaml                           # 可物化业务仓全集、基线、metadata、生命周期与 Context 配置
├── AGENTS.md                          # 团队跨仓协作规范（含 <!-- aiw:start/end --> 托管块）
├── docs/                              # 团队常青业务文档（架构、领域契约、跨仓拓扑）
├── .agents/
│   └── skills/                        # 业务通用 Skills + AIW 内置 Skill（aiw + references）
├── .aiw/
│   ├── change.yaml                    # [Change worktree] 本次需求选中的业务仓子集
│   ├── context/                       # [Change worktree, opt-in] 活跃的渐进式 Change Context
│   ├── archive/                       # [Change worktree, opt-in] 冻结的不可变历史归档 ZIP
│   ├── aiw-toolchain.env              # 无 Node 容器版本锁（可选提交）
│   └── bootstrap-aiw.sh               # 无 Node 容器校验安装脚本
├── aiw.code-workspace                 # 本机忽略的 VS Code 多仓工作区
└── repos/                             # 本机忽略的业务仓 worktree 符号链接
    ├── web -> ...
    └── api -> ...
```

## 1. 按业务语义选仓：`metadata` 与 `repo list`

在 `aiw.yaml` 中为每个业务仓补充自由扩展的 `metadata`（例如职责描述、技术栈标签、服务名、负责人团队等）：

```yaml
repos:
  web:
    remote: git@github.com:example/web.git
    base: main
    metadata:
      description: 账户中心前端（React）
      tags: [frontend, account]
      service: account-web
```

AIW 不依据 `metadata` 改变 Git 或 worktree 行为，但会在 `aiw repo list --json` 中原样返回。当新业务需求到达时，Agent 可先读取 `aiw repo list --json` 与 `docs/`，结合业务语义快速决定本次需要挂载哪些仓库，再写入 `.aiw/change.yaml` 物化。

> 安全提示：请勿在 `metadata` 中存放任何密钥、令牌或个人本机路径。

## 2. 托管 `AGENTS.md` 与 Skills 分发

### 托管区块保护

`aiw init` 与 `aiw agents sync` 只替换 `AGENTS.md` 中成对的 `<!-- aiw:start -->` 与 `<!-- aiw:end -->` 之间的内容，**区块外的所有团队自定义规则原样保留**。

- 未开启 Context 时，区块包含多仓 Git 隔离与交付规则；
- 开启 Context 后，区块自动追加 Change Context 渐进召回与归档规则；
- 若标记缺失配对、顺序异常或 `AGENTS.md` 是符号链接，AIW 拒绝写入以防误破坏。

### Skills 维护

- `aiw init` 默认通过社区 `npx skills add` 从公开仓库以项目级、非交互、复制模式安装统一的 `aiw` Skill 与 references（Context 仍由配置启用）。
- 缺少 Node / `npx` 时，自动使用 Go 二进制内置的同版本 Skill 快照兜底，且绝不覆盖已有不同内容的同名文件。
- 使用自定义 Skill 分发器时可传 `--skip-skills`。后续 Skill 升级由社区 `skills` CLI 或团队工具完成。


### v1.0.0 Skill 迁移

v1.0.0 的 Skill 分发名称发生 breaking change。旧安装器参数、Agent 入口引用与 Skill 发现配置需要从 `aiw-init`、`aiw-reference`、`aiw-context` 迁移为唯一的 `aiw`。其四个 references 提供初始化、跨仓工作流、Change Context 与单会话归档指引。曾使用独立 `aiw-archive-session` 入口的项目也迁移至 `aiw`。

待 v1.0.0 制品与相应 Skill 源发布后：

1. 按项目原有包管理器或经校验的 bootstrap 更新 AIW 版本锁到 v1.0.0。
2. 用原 Skill 安装器在项目范围安装 `aiw`（社区安装器可用 `npx skills add KiritoKing/aiw-cli --skill aiw --agent universal --copy --yes`），确认入口和四个 references 完整。已启用 Context 的旧项目也可执行 `aiw context enable` 补装统一 Skill；旧文件原样保留。
3. 将调用或配置中的旧入口名称统一改为 `aiw`。已有旧 Skill 文件及自定义改动保留，确认新入口及自定义内容后由项目维护者处理旧入口，CLI 不会自动删除或覆盖它们。
4. 执行 `aiw agents sync`、`aiw lint --json`，核对托管块和项目配置。Context 仍由 `context.enabled` 控制，原 v1 活跃上下文与归档继续使用。

全局规则迁移独立进行。新写入入口为 `sync-ai-context rules generate/check --source ... --profile ... -o ...`（`check --fix` 支持修复）；同一输出快照只选择一个写入者。v1.0.0 保留 `aiw rules` 完整兼容，双端验收且至少经历一个兼容版本后再评估移除。

---

## 3. 渐进式 Change Context（可选能力）

跨仓需求往往横跨多个会话甚至多个 Agent Harness（例如规划、编码、联调、验收分别由不同会话完成）。`aiw context` 提供分层召回、结构化沉淀与不可变归档机制，避免每次新会话都把海量历史记录一次性塞进上下文窗口。

### 开启方式

```bash
# 方式 A：新建 Agent Repo 时开启
aiw init ~/agent-repos/account-stack --with-context

# 方式 B：已有 Agent Repo 一键开启（自动更新 aiw.yaml、AGENTS.md 并安装 aiw skill）
aiw context enable
```

默认配置（位于 `aiw.yaml` 的 `context` 字段）：

```yaml
context:
  enabled: true
  indexMaxTokens: 1000       # L0 index.md 离线 o200k_base Token 上限
  indexMaxBytes: 4800        # L0 index.md 字节上限
  repoSummaryMaxRunes: 80    # 单仓摘要字符上限
  docsDirs: [docs]           # recall --query 默认同时检索的常青文档目录
  archiveDir: .aiw/archive   # 不可变 ZIP 归档输出目录
  closeGate: true            # change close 时阻止未归档的活跃上下文
```

### 单会话软归档

Change 仍在进行时，可按 [会话归档 reference](../../skills/aiw/references/archive-session.md) 将已确认的 ADR 和交付里程碑写入活跃 Context。`aiw context check --json` 必须成功退出且返回 `status: ok`，再通过当前 Harness 已验证的可逆归档能力归档目标会话。缺少归档能力时保留 Context 记录。整份 Change 的 ZIP 归档仍由 `aiw context archive` 负责。

### L0 / L1 / L2 渐进式召回模型

| 层级 | 内容 | 读取方式 |
| --- | --- | --- |
| **L0 路由卡** | 当前目标、阶段、焦点、各仓一行摘要、活跃决策与阻塞索引（受 Token 预算严格约束） | 会话启动时读 `.aiw/context/index.md` 或执行 `aiw context brief --live` |
| **L1 结构化切片** | 需求列表、活跃/已替代决策、外部资产（PRD/MR/工单）、开放事项、单仓详情与时间线 | `aiw context recall --repo <name>` / `--decisions active` / `--open-items` / `--requirements` / `--kind doc,mr` / `--history` |
| **L2 深度资料** | 专题分析笔记（`topics/<slug>.md`）、常青文档（`docsDirs`）与历史归档 ZIP | `aiw context recall --topic <slug>` / `--query <kw>` / `--archives` / `--archive <id> [--file <member>]` |

### 日常记录与维护

```bash
# 初始化当前 Change 上下文
aiw context init --title "Account flow" --goal "Align web and API" --stage design

# 记录需求、外部资产、决策（支持 --supersedes 建立双向替代）、单仓进度、专题笔记与时间线备注
aiw context record requirement --id REQ-001 --title "Confirm callback schema" --scope web,api
aiw context record asset --kind doc --title "API Spec" --url https://example.org/spec --scope api
aiw context record decision \
  --title "Use shared callback" \
  --decision "Web posts signed payload to API" \
  --rationale "Matches v2 spec" \
  --source-url https://example.org/spec \
  --scope web,api \
  --durability long_term \
  --actor alice --harness codex
aiw context record repo --name web --summary "Integration ready" --append-note "Contract tests passed"
aiw context record topic --slug schema --title "Payload Schema" --body-file ./schema.md

# 从结构化真值重建派生视图（index.md / decisions.md）
aiw context rebuild

# 离线体检：o200k_base Token 预算、字节预算、单仓摘要长度、视图漂移、选仓覆盖与凭据扫描
aiw context check --json
```

> **安全与并发**：所有 Context 写入使用按真实 worktree 路径隔离的本机文件锁与原子替换，并自动扫描输入和整个活跃目录中的疑似凭据（密钥、令牌等）。

### 交接进行中的 Change（`aiw context handoff`）

当进行中的跨仓任务需要交接给另一位开发者、另一个会话或另一个 Agent Harness 时，可直接从当前活跃的 Change Context 导出只读交接摘要，无需维护第二份任务状态：

```bash
# 记录验收条件、待接手动作与验证证据
aiw context record open-item --id TODO-001 --title "Check retry behavior" --detail "Verify repeated submission creates one order"
aiw context record asset --kind report --title "Contract tests" --summary "12 passed. Retry test pending."

# 导出 Markdown 交接摘要（--next 仅出现在本次导出，不写回存储）
aiw context handoff --next "Run the retry test before review"

# 导出结构化 JSON 并附加当前 worktree 实时就绪/脏改动统计
aiw context handoff --live --json
```

- **内容投影**：直接校验并读取活跃 v1 数据，输出标题、目标、阶段、焦点、更新时间、需求及详情、按名称排序的各仓摘要、生效决策、未解决事项以及 `report` / `pipeline` / `mr` 资产摘要（保留 ID 供接手者复核；`--json` 空集合输出 `[]`）。不会自动推断验收通过。
- **实时状态（`--live`）**：仅当当前分支与记录的 Change 分支一致时，复用 `aiw change status` 追加根仓就绪/脏状态及已挂入业务仓总数、就绪数和脏改动数。`ready` 只代表工作区 setup 就绪，不代表业务验收完成。
- **共享与安全边界**：只向 `stdout` 输出，不修改活跃文件、不生成交接文件、不联网发送；不导出完整时间线、主体身份、工作树路径、远端 URL、专用链接字段或文档正文，并在导出前检查疑似凭据。自由文本仍可能包含项目细节，分享前请核对受众。
- **接手复核**：接手方应重新核对当前分支、权限与工作树状态，并按 ID 用 `aiw context recall --requirements --open-items --decisions active` 与 `aiw context recall --kind report,pipeline,mr` 核查原始来源。旧版客户端可组合 `aiw context brief --live` 与上述 `recall` 命令。

### 反哺常青文档与不可变 ZIP 归档

需求收尾阶段遵循 **default-deny（默认不反哺）** 原则，避免临时上下文污染长期文档：

```bash
# 1. 筛选具备充分证据的反哺候选（仅生效且有依据的 long_term 决策，或带依据+可复查来源的跨仓决策）
aiw context promote-candidates

# 2. 团队评审后将确认长期有效的内容写入 docsDirs（如 docs/callback.md）

# 3. 冻结为确定性不可变 ZIP 归档（固定成员时间戳与权限，校验可读后才清空活跃区，同名拒绝覆盖）
aiw context archive \
  --id 2026-12-account-flow \
  --outcome "Web and API validated and merged" \
  --promoted "docs/callback.md"

# 4. 后续无需解压即可检索或读取历史归档
aiw context recall --archives
aiw context recall --archive 2026-12-account-flow --file topics/schema.md
aiw context recall --query callback --include-archive
```

- `archive --force` 仅允许跳过**非安全类**检查告警（如预算超限），**绝不能绕过凭据安全检查**。
- 归档 ZIP 保存在当前 Change worktree 的 `archiveDir` 中，请在控制面删除根 worktree 前按团队流程提交或保留。
