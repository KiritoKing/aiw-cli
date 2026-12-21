# 多仓工作流组织

AIW 的核心工作流是一条确定性的五阶段流水线，把「跨仓协调」与「各业务仓独立交付」清晰解耦：

```text
全集 (aiw.yaml)
  └─▶ 需求子集 (.aiw/change.yaml)
        └─▶ 物化 (aiw change materialize：bare store + worktree + repos/ 软链 + workspace)
              └─▶ 初始化 (逐仓 setup 脚本，全部成功方就绪 ready: true)
                    └─▶ 回收 (aiw change close：逐仓 cleanup + 风险门禁 + 释放 worktree)
```

## 职责边界：根仓 vs 业务仓

- **上层控制面**（Paseo、Codex App 或人工 Git 命令）负责创建和销毁 Agent Repo 的 Change worktree，并驱动 Agent 会话。
- **Agent** 在根仓内维护跨仓方案、需求上下文与交接记录；检查和交付具体业务代码时，明确进入 `repos/<name>`（例如 `git -C repos/web status`），遵循各业务仓自身的 `AGENTS.md`、测试和 MR 流程。
- **AIW** 只管理本机 `AIW_HOME`（默认 `~/.local/share/aiw`）中的业务 bare store、业务 worktree、`repos/<name>` 符号链接和 `aiw.code-workspace`：
  - 根仓 `git status` / `git diff` 不会包含 `repos/` 下的业务改动。
  - 原本地业务 checkout 绝不会被修改。
  - 物化过程绝不隐式 `fetch`、`clone`、`push` 或合并代码。

## 阶段一：全集与本机登记

在 Agent Repo 根目录的 `aiw.yaml` 中声明团队固定的仓库全集。仓库键名即为仓库 ID，物化路径固定为 `repos/<name>`。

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
      args: ["--mode", "worktree"]
    cleanup:
      command: ./scripts/aiw-cleanup.sh
      args: []
  api:
    remote: git@github.com:example/api.git
    base: main
```

每台开发机只需登记一次本地业务 checkout：

```bash
aiw repo scan ~/Code                      # 递归扫描，遇到 .git 即停止深入，拒绝歧义匹配
aiw repo register web --source ~/Code/web # 显式登记单个仓库
aiw repo list --json                      # 查看配置全集、metadata 与本机登记状态
aiw repo sync [name]                      # 显式 fetch 最新基线到 bare store
```

## 阶段二：需求子集（`.aiw/change.yaml`）

在控制面创建好的 Change worktree 中，通过 `.aiw/change.yaml` 指定本次需求需要物化的子集：

```yaml
version: 1
repos:
  - web
  - api
```

`.aiw/change.yaml` 是控制面与流程框架中立的文件：

- 既可由 OpenSpec、自定义工作流或人工直接写入并自行提交；
- 也可通过 `aiw change select`（TTY 支持交互多选，非交互用 `--repo <name>`）、`aiw change add-repo <name>`、`aiw change remove-repo <name>` 修改。**AIW 只对自己修改的选择清单执行自动提交**，不提交外部流程写入的清单。

## 阶段三与四：物化与逐仓初始化

运行 `aiw change materialize` 执行协调：

1. **校验与建树**：核对清单、本机登记、基线提交及同名分支冲突，在 `AIW_HOME` 中为每个选中业务仓创建与根仓当前分支**同名**的业务分支与 worktree，并在 `repos/<name>` 建立符号链接；同时同步 `aiw.code-workspace`（除非关闭 `vscode.autoSync`）。
2. **动态范围缩减**：若此前已物化的仓库被移出 `.aiw/change.yaml`，AIW 会先执行该仓 `cleanup`，确认无本地未提交/未跟踪文件后才释放其 worktree；若存在本地文件则阻止自动释放，等待人工核查后显式运行 `aiw change cleanup <name>` 再重试物化。
3. **逐仓 `setup`**：结构调整完成后，按仓库名顺序在每个已选业务 worktree 内执行 `setup`。**每次 `materialize` 都会重跑全部已选仓库的 `setup`**，全部成功后根仓 `change status --json` 才返回 `ready: true`。

### 生命周期脚本约定

- **配置来源**：读取**当前 Change 工作区**的 `aiw.yaml`（包含未提交修改，执行前请核对脚本来源）。已有业务 worktree 保留创建时的基线 SHA（`baseSha`）；修改 `base` 仅影响后续新建的 worktree。
- **执行方式**：直接 `exec` 可执行文件，**不经过 shell**；相对路径以对应业务仓 worktree 为基准目录。
- **注入环境变量**：
  - `AIW_CHANGE_ROOT`：当前 Agent Repo Change worktree 根路径
  - `AIW_CHANGE_BRANCH`：当前 Change 分支名
  - `AIW_REPO_NAME`：当前业务仓 ID
  - `AIW_REPO_PATH`：当前业务仓 worktree 路径
  - `AIW_LIFECYCLE_ACTION`：`setup` 或 `cleanup`
  - `AIW_LIFECYCLE_ACTIVE=1`：防护标志，禁止在 `setup`/`cleanup` 脚本内递归调用 `aiw change *` 命令。
- **可重试性**：脚本应设计为幂等或支持重试。

### 失败恢复与诊断

| 场景 | 推荐命令 | 说明 |
| --- | --- | --- |
| 某个业务仓 `setup` 失败 | `aiw change setup` 或 `aiw change setup <name>` | worktree 与软链会被保留，修复环境后可续跑待执行/失败仓库，或显式重跑单仓 |
| 进程中断导致 worktree/软链不一致 | `aiw change repair` | 恢复 worktree 与软链，**不自动重放脚本**（中断中的脚本结果未知，需显式重试） |
| 缩减范围时目标仓有本地改动 | `aiw change cleanup <name>` | 人工检查文件后显式清理，再重试 `materialize` |
| 查看本机所有 Change 与孤儿 worktree | `aiw change list --json` / `aiw doctor --json` | 根目录已消失的 Change 标记为 `stale`（`rootExists: false`） |

## 阶段五：安全回收（`aiw change close`）

控制面的 cleanup script 应调用 `aiw change close`，**只有退出码为 0 时才删除 Agent Repo 的根 worktree**。

关闭流程包含三层风险门禁：

1. **远端分支校验**：逐一对比 Agent Repo 与各业务仓远端同名分支 SHA。远端不存在、不可达或落后于本地 HEAD 时要求确认（非交互模式需显式传 `--allow-unpushed`）。
2. **本地改动校验**：检测将被删除的业务 worktree 中是否存在未提交、未跟踪或忽略文件（非交互模式需显式传 `--discard-changes`）。
3. **上下文归档门禁**：若开启了 Change Context 且 `context.closeGate` 为 `true`（默认），存在活跃未归档的 `.aiw/context/state.json` 时会阻止关闭（先归档或非交互显式传 `--allow-unarchived`）。

执行顺序：**前置风险检查 → 逐仓执行 `cleanup` → 再次校验远端与待丢弃内容 → 释放业务 worktree 与 `repos/` 软链**。

- 即使某个已挂载业务仓后续被从 `aiw.yaml` 中删除，AIW 仍会依据本机状态记录的 Store 与 cleanup 定义（或依次从 HEAD、`origin/<base>`、本地基线恢复历史定义）安全完成清理。
- 关闭过程保留所有 Git 分支与根 worktree。

## VS Code 多仓工作区

`init`、`change materialize` 和 `change repair` 默认在 Agent Repo 根目录生成 `aiw.code-workspace`，包含根仓 `.` 与当前 `aiw.yaml` 中**全部**业务仓的 `repos/<name>` 相对路径（不按 `.aiw/change.yaml` 过滤）。

- 文件通过本机 Git `info/exclude` 精确忽略，不修改 `.gitignore`。
- 修改 `aiw.yaml` 后可手动运行 `aiw workspace sync` 刷新；如需关闭自动同步，可在 `aiw.yaml` 设置 `vscode.autoSync: false`。
- 每次同步整份覆盖 `aiw.code-workspace`（拒绝覆盖符号链接），请勿在其中存放需长期保留的自定义编辑器设置。
