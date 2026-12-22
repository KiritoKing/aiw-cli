# AI 开发者与控制面集成指南

本文档面向两类读者：

1. **在多仓项目中使用 AIW 的 AI Agent / Harness**（Codex、Claude Code、Antigravity 等）；
2. **对接 AIW 的上层控制面与自动化编排器**（如 Paseo、Codex App 或自研工作流引擎）。

快速机器可读索引请同时参阅根目录 [`llms.txt`](../../llms.txt)。

## 1. 控制面集成契约

AIW 与上层控制面遵循严格的边界分工：

```text
控制面 (Paseo / Codex App / 编排器)            AIW CLI
──────────────────────────────────            ──────────────────────────────────
1. 创建 Agent Repo 的 Change worktree
2. 驱动 Agent 进行方案设计（Propose）
   └─ 写入 .aiw/change.yaml
3. 触发物化 ─────────────────────────────────▶ aiw change materialize --no-input
                                                ├─ 挂载 repos/<name> worktree
                                                ├─ 同步 aiw.code-workspace
                                                └─ 逐仓执行 setup
4. 校验就绪 ─────────────────────────────────▶ aiw change status --json
   └─ 仅当 agent-repo.ready == true 时分发任务
5. Agent 在 repos/<name> 各自完成代码/测试/MR
   （可选）通过 aiw context record/recall 协同
6. 清理钩子 (cleanup script) ────────────────▶ aiw change close --no-input [...]
                                                ├─ 检查远端分支 / 脏文件 / 未归档 Context
                                                ├─ 逐仓执行 cleanup
                                                └─ 释放业务 worktree 与 repos/ 软链
7. 仅在 exit code == 0 后删除根 worktree
```

> **重要不变量**：如果 `aiw change close` 返回非零退出码，控制面**不得**强制删除 Agent Repo 的根 worktree，否则可能遗留孤儿业务 worktree 或丢失未推送改动。

## 2. 非交互执行与输出约定

- **显式禁用交互**：脚本与 Agent 调用请传递 `--no-input`（当环境变量 `CI` 非空、启用 `--json` 或任一标准流重定向时，AIW 也会自动禁用交互和颜色）。
- **指定运行目录**：使用 `-C <dir>` 或 `--cwd <dir>` 替代子 shell `cd`，保证路径解析一致。
- **结构化输出**：所有核心查询与体检命令均支持 `--json`，且 JSON 只写入 `stdout`；`--verbose` 的脱敏 Git 诊断日志写入 `stderr`，不污染 JSON 解析。
- **确定性退出码**：
  - 常规命令：`0` 成功，`1` 失败。
  - `aiw rules check`：`0` 通过，`1` 存在漂移或快照缺失（stdout 仍输出结构化报告），`2` 配置/预算/运行错误。

## 3. 核心 JSON 契约速览

### `aiw repo list --json`

返回数组，按仓库名排序，供 Agent 按 `metadata` 选仓：

```json
[
  {
    "name": "web",
    "remote": "git@github.com:example/web.git",
    "base": "main",
    "metadata": { "description": "Customer web app", "tags": ["frontend"] },
    "registered": true,
    "source": "/Users/dev/Code/web",
    "store": "/Users/dev/.local/share/aiw/stores/..."
  }
]
```

### `aiw change status --json`

返回数组，首项固定为 `repo: "agent-repo"`，其余为已挂载业务仓。**派发业务任务前须确认首项 `ready === true`**：

```json
[
  {
    "repo": "agent-repo",
    "path": "/abs/path/to/change-worktree",
    "git": { "branch": "feat/example", "head": "abc1234", "dirty": false },
    "drift": false,
    "active": true,
    "phase": "ready",
    "ready": true
  },
  {
    "repo": "web",
    "path": "/Users/dev/.local/share/aiw/worktrees/.../web",
    "git": { "branch": "feat/example", "head": "def5678", "dirty": false },
    "baseSha": "def5678...",
    "drift": false,
    "active": true,
    "ready": true,
    "setup": "success"
  }
]
```

### `aiw change list --json` & `aiw doctor --json`

- `change list --json` 返回 `[{ branch, phase, root, rootExists }]`，按分支名排序。
- `doctor --json` 返回 `{ ok, root?, checks: [{ name, status, detail }] }`，其中 `status` 为 `pass` / `info` / `warn` / `fail`；存在任一 `fail` 时退出码非零，但仍输出完整 JSON。

### `aiw context ... --json`

`context` 下全部子命令（`brief`、`handoff`、`recall`、`record`、`check`、`promote-candidates`、`archive` 等）均支持全局持久化 `--json` 标志。其中 `aiw context handoff --live --json` 适合跨会话或跨 Harness 交接进行中的 Change：在 Context 锁内只读投影目标、需求、各仓进度、未解决事项、生效决策、验证资产摘要与实时就绪/脏改动统计，空集合固定为 `[]`，且不修改任何状态文件。

## 4. 内置 Agent Skills

AIW 随源码与 Go 二进制内置四份符合 Agent Skills 规范的指令文件（位于 [`skills/`](../../skills/)）：

| Skill | 适用时机 | 关键职责 |
| --- | --- | --- |
| [`aiw-init`](../../skills/aiw-init/SKILL.md) | 初始化 Agent Repo 与登记业务仓 | 引导 `aiw init`、配置 `aiw.yaml`、`repo scan/register` 与基线同步 |
| [`aiw-reference`](../../skills/aiw-reference/SKILL.md) | 日常跨仓需求开发与关闭 | 引导选仓、`materialize`、`status --json` 门禁、分仓交付、故障恢复与 `change close` |
| [`aiw-context`](../../skills/aiw-context/SKILL.md) | 启用 `context.enabled: true` 时 | 引导会话启动读 L0、按需 `recall`、无感记录决策/进展、只读 `handoff` 交接导出、default-deny 反哺与 `archive` |
| [`aiw-archive-session`](../../skills/aiw-archive-session/SKILL.md) | 启用 `context.enabled: true` 且需归档单条会话时 | 将当前或已完成会话的 ADR 决策与里程碑沉淀至 `.aiw/context/`，通过 `aiw context check` 门禁后，在任意支持归档的 Harness（如 Paseo、Antigravity 等）上执行可恢复软归档（不触碰 Change 级 `aiw context archive` 或删除会话） |

四份 Skill 均包含 `<!-- AIW-GO-WORKTREE-V1 -->` 兼容标记，用于在通过社区 `npx skills add` 安装时核对版本一致性。

## 5. 并发与锁语义

AIW 在本机通过 `gofrs/flock` 协调多 Agent 并发调用，不会静默破坏状态文件：

- **仓库登记锁**：`$AIW_HOME/registry.lock`（保护 `repo register / scan / sync`）
- **Change 状态锁**：按项目与分支隔离（保护 `change select / materialize / setup / cleanup / repair / close`）
- **Context 锁**：按真实 worktree 路径隔离（保护 `context` 读写，业务 `cleanup` 钩子可安全调用 `context` 命令而不与 Change 锁死锁）
- **Rules 目录锁**：保护同目录 `rules generate / check --fix` 的原子替换

竞争锁时会给出提示并响应 `SIGINT` / `SIGTERM` 取消。通过 `@chlrc/aiw` npm 启动器运行时，Node 包装器会完整转发 `SIGINT`、`SIGTERM` 与 `SIGHUP` 给 Go 子进程，确保锁与临时文件安全退出。
