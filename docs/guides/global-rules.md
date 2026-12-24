# 全局规则维护（兼容冻结）

新迁移使用 `sync-ai-context rules generate/check --source ... --profile ... -o ...`，检查支持 `--fix`。同一快照仅使用一个写入者。`aiw rules` 命令兼容冻结，双端验收且至少一个兼容版本后另行批准删除。以下保持原有 AIW 命令契约供迁移期间使用。

当团队或个人同时使用多个 AI Coding Harness（如 Codex、Claude Code、Antigravity、Cursor 等），每个工具都有自己的全局指令文件（如 `~/.codex/AGENTS.md`、`~/.claude/CLAUDE.md`、`~/.gemini/GEMINI.md`）。如果手工拷贝维护，公共安全规范和执行习惯很快就会漂移，且容易在不经意间突破提示词 Token 预算。

`aiw rules` 提供了完全独立于 Agent Repo 的 **Segments → Compose → Link** 规则治理体系：**不需要 `aiw.yaml`、`AIW_HOME`、Git 或 Node.js**，可在任意目录离线运行。

## 核心工作流：Segments → Compose → Link

```text
规则中心仓库（Git 版本管理）
├── rules/
│   ├── config.yaml                  # 声明默认预算、Tokenizer 与各 Harness 的 Profile
│   ├── sections/                    # [1. Segments] 原子化规则片段
│   │   ├── security.md
│   │   ├── execution.md
│   │   ├── cost.md
│   │   ├── codex-extra.md
│   │   └── agy-delegation.md
│   └── generated/                   # [2. Compose] 按 Profile 生成并校验预算的快照
│       ├── codex/AGENTS.md
│       └── agy/AGENTS.md
│
└── 目标位置（如 ~/.codex/AGENTS.md）  # [3. Link] 符号链接指向快照，或原地保留槽位外特定规则
```

### 1. Segments（片段拆分与中心化版本管理）

把全局规则按主题拆成独立的 Markdown 文件，放在与 `config.yaml` 同级的 `sections/<id>.md` 中：

- 片段 ID 须符合 `^[a-z][a-z0-9-]*$`（小写字母开头，可含数字与连字符）。
- 所有片段放入同一个 Git 仓库中审查、打 tag 与回溯历史，实现**跨仓、跨机器的中心化版本管理**。

### 2. Compose（按 Profile 组装与离线 Token 预算）

编写 `rules/config.yaml`（支持严格 YAML 校验，未知键会直接报错）：

```yaml
version: 1
defaults:
  profile: default
  placement: tail        # 新增托管块插入位置：head 或 tail
  max_tokens: 2000       # 整份快照的 Token 上限
  tokenizer: o200k_base  # 内置离线词表：o200k_base 或 cl100k_base
profiles:
  default:
    sections: ["*"]      # ["*"] 表示按片段名升序包含全部片段
  codex:
    sections: [security, execution, cost, codex-extra]
  antigravity:
    sections: [security, execution, cost, agy-delegation]
```

组装快照或检查漂移：

```bash
# 按 Profile 生成/更新快照
aiw -C ~/rule-repo rules generate --profile codex -o rules/generated/codex/AGENTS.md

# 在选定 Profile 内临时筛选子集（保留 Profile 配置顺序）
aiw -C ~/rule-repo rules generate --profile codex --sections security,execution -o ./AGENTS.md

# 只读检查漂移与 Token 预算（适合本地 pre-commit 或 CI）
aiw -C ~/rule-repo rules check --profile codex -o rules/generated/codex/AGENTS.md --json

# 检测到漂移时原地修复
aiw -C ~/rule-repo rules check --profile codex -o rules/generated/codex/AGENTS.md --fix
```

### 3. Link（托管槽位保留 + 软链安全透写）

AIW 使用显式槽位标记包裹每个片段：

```markdown
<!-- 你可以把某台机器或特定 Harness 的私有规则写在槽位外，AIW 会逐字节保留 -->

<managed-section-start:security>
## 全局安全边界
...
</managed-section-end:security>

<managed-section-start:execution>
## 执行习惯
...
</managed-section-end:execution>
```

写入与分发特性：

- **基础规则同步，特定规则保留**：已有托管块原位更新；槽位之外的所有字节（包括特定 Harness 的手写补充、注释、空行与换行风格）完整保留。新增片段按 `placement`（`head` 或 `tail`）插入。
- **软链安全透写**：当 `-o/--output` 是一个有效符号链接时，AIW 会解析并原子更新其指向的常规文件，**保留符号链接本身与目标文件权限**。你可以先将 `~/.codex/AGENTS.md` 软链到规则仓快照，再通过 `aiw rules generate` 直接更新。
- **并发与破坏防护**：
  - 拒绝写入指向源片段/配置的循环路径；
  - 槽位标记损坏、未闭合或整份快照超出 `max_tokens` 时拒绝写入；
  - 同目录写入使用目录文件锁协调并发 AIW 进程，并在原子替换前比对目标文件身份与原文，防止覆盖并发修改。

## 退出码与 CI 门禁

`aiw rules` 具备明确的退出码契约，方便直接接入 CI 或 Git Hooks：

| 退出码 | 含义 |
| --- | --- |
| `0` | `check` 通过（无漂移且未超预算），或 `generate` / `check --fix` 成功 |
| `1` | 只读 `rules check` 发现快照缺失或存在漂移（结果仍会输出到 stdout，含 `--json`） |
| `2` | 参数错误、YAML/标记格式损坏、超出 Token 预算或文件系统写入错误 |

`--json` 输出示例：

```json
{
  "status": "ok",
  "profile": "codex",
  "sections": ["security", "execution", "cost", "codex-extra"],
  "placement": "tail",
  "output": "rules/generated/codex/AGENTS.md",
  "resolvedOutput": "/abs/path/to/rules/generated/codex/AGENTS.md",
  "tokenizer": "o200k_base",
  "tokens": 1420,
  "maxTokens": 2000,
  "drift": false,
  "updated": false
}
```
