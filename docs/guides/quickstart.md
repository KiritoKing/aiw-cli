# 10 分钟快速上手

本指南带你从安装开始，完成一次完整的「业务域 Agent Repo → 选仓物化 → 上下文协作 → 安全回收」流程，并附带 `aiw rules` 独立使用示例。

## 前置依赖

- **macOS 或 Linux**（`arm64` / `x64`）
- **Git CLI**（已在 `PATH` 中，或通过 `AIW_GIT` 指定）
- **Node.js 18+**（如使用 npm / `npx` 安装）或 **Go 1.22+**（如从源码安装）

## 第一步：安装或直接运行 AIW

```bash
# 推荐：全局安装（也可直接用 npx -y @chlrc/aiw@0.3.0 <cmd> 免安装运行）
npm install -g @chlrc/aiw

# 验证版本与环境健康
aiw version
aiw doctor
```

> 团队 Agent Repo 中推荐通过 `npm install --save-dev --save-exact @chlrc/aiw@0.3.0` 将版本写入 `package.json` 与 lockfile，成员和 CI 统一通过 `npx aiw` 调用同一版本。

## 第二步：初始化一个业务域 Agent Repo

```bash
# 创建并初始化一个按业务域聚合的 Agent Repo（--with-context 同时开启 Change Context）
aiw init ~/agent-repos/account-stack --with-context
cd ~/agent-repos/account-stack
```

`aiw init` 会生成：

- `aiw.yaml`：固定业务仓全集配置
- `AGENTS.md`：包含 `<!-- aiw:start -->` / `<!-- aiw:end -->` 托管区块（多仓 Git 规则与上下文规则）
- `.gitignore`：加入 `/repos/` 忽略规则
- `.agents/skills/`：安装 `aiw-init`、`aiw-reference`（以及 `--with-context` 时的 `aiw-context`、`aiw-archive-session`）
- `.aiw/aiw-toolchain.env` 与 `.aiw/bootstrap-aiw.sh`：无 Node 容器可用的 SHA-256 锁脚本
- `aiw.code-workspace`：自动生成的 VS Code 多仓工作区（通过本机 `info/exclude` 忽略）

## 第三步：在 `aiw.yaml` 声明业务仓全集

编辑 `aiw.yaml`（注意：不要写任何个人本机路径，也不要在 HTTP(S) URL 中携带凭据）：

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
    metadata:
      description: Account backend API
      tags: [backend]
context:
  enabled: true
```

提交初始化后的 Agent Repo 变更到主分支：

```bash
git add aiw.yaml AGENTS.md .gitignore .aiw .agents
git commit -m "chore: initialize account-stack agent repo"
```

## 第四步：登记本机已有业务仓

AIW 不会在物化时隐式 clone 或 fetch，而是从你本机已有的业务 checkout 创建独立 bare store（原 checkout 绝不被修改）：

```bash
# 方式 A：批量扫描目录并自动匹配 aiw.yaml 中声明的仓库
aiw repo scan ~/Code

# 方式 B：逐仓显式登记
aiw repo register web --source ~/Code/web

# 查看登记状态与元数据
aiw repo list
```

需要更新远端基线时，显式执行：

```bash
aiw repo sync          # 同步全部已登记仓库
aiw repo sync web      # 仅同步指定仓库
```

## 第五步：在 Change Worktree 中选仓与物化

在控制面（如 Paseo、Codex App 或 `git worktree add`）为新需求创建 Agent Repo 的 Change worktree（例如分支 `feat/account-callback`），进入该 worktree：

```bash
# 1. 选择本次需求需要的业务仓子集（交互终端可直接运行 aiw change select 勾选）
aiw change select --repo web --repo api

# 2. 物化：创建同名分支的业务 worktree、挂载 repos/ 软链，并逐仓执行 setup
aiw change materialize

# 3. 确认就绪状态（Agent / 脚本建议消费 JSON）
aiw change status --json
```

物化完成后，工作区布局如下：

```text
account-stack (Change worktree: feat/account-callback)
├── aiw.yaml
├── .aiw/change.yaml
├── aiw.code-workspace
└── repos/
    ├── web -> ~/.local/share/aiw/worktrees/.../web   (branch: feat/account-callback)
    └── api -> ~/.local/share/aiw/worktrees/.../api   (branch: feat/account-callback)
```

此时可在 VS Code 中打开 `aiw.code-workspace`，或分别在 `repos/web`、`repos/api` 中运行测试、提交、推送和创建 MR。

## 第六步：使用 Change Context 跨会话沉淀（可选）

```bash
# 初始化本次需求的活跃上下文
aiw context init --title "Account callback" --goal "Align web and API callback contract"

# 会话开始时读取 L0 路由卡（--live 同时附带各业务仓实时 Git 状态）
aiw context brief --live

# 记录跨仓决策与单仓进展
aiw context record decision \
  --title "Unified callback payload" \
  --decision "Web posts signed payload to /v2/callback" \
  --scope web,api \
  --rationale "Confirmed with API spec" \
  --source-url https://example.org/spec

aiw context record repo --name web --summary "Callback handler implemented and tested"

# 交付前检查预算/凭据，筛选可反哺常青文档的候选，并冻结为不可变 ZIP 归档
aiw context check
aiw context promote-candidates
aiw context archive --id 2026-12-account-callback --outcome "Web and API merged"
```

## 第七步：安全回收业务 Worktree

需求完成并推送各业务仓后，由控制面的 cleanup script（或人工）执行：

```bash
aiw change close
```

`aiw change close` 会逐仓执行 `cleanup`、核对远端同名分支一致性、检查未提交改动与未归档 Context，全部通过后才释放业务 worktree 与 `repos/` 软链（保留所有分支与根 worktree 供控制面删除）。

---

## 附：独立使用全局规则维护（`aiw rules`）

`aiw rules` 无需 `aiw.yaml` 或 Git，可在任意规则仓库单独运行：

```bash
aiw -C ~/rule-repo rules generate --profile codex -o rules/generated/codex/AGENTS.md
aiw -C ~/rule-repo rules check --profile codex -o rules/generated/codex/AGENTS.md --json
```

继续阅读：

- [多仓工作流组织](./multi-repo-workflow.md)
- [Agent Repo 与 Change Context](./agent-repo.md)
- [全局规则维护](./global-rules.md)
- [CLI 命令参考](../reference/cli.md)
