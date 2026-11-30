# AIW 分板块 AGENTS.md 规则同步与预算检查

日期：2026-11-21

## 现状与目标

`aiw` 现有 `aiw agents sync` 仅面向包含 `aiw.yaml` 的项目级 Agent Repo，在 `<AgentRepo>/AGENTS.md` 中维护单一固定的 `<!-- aiw:start -->` / `<!-- aiw:end -->` 多仓 Git 协作规则区块。

跨项目共享或全局 `AGENTS.md`（例如多客户端分 profile 复用的全局规则仓库）需要按模块源文件（`rules/sections/*.md`）和 profile 配置（`rules/config.yaml`）组合生成 `<managed-section-start:<id>>` / `</managed-section-end:<id>>` 托管块，并在不修改未托管自定义文本的前提下执行离线 Token 预算检查与漂移检测。此前该能力由外部 Node.js 脚本（`scripts/rules.mjs`）提供，依赖本地 Node.js 与 `pnpm` 环境。

本次变更为 `aiw` 新增独立顶层命令组 `aiw rules`，以纯 Go（保持 `go 1.22` 基线，运行时零 Node.js 与网络依赖）原生提供 `generate` 与 `check [--fix]`，同时保持 `aiw agents sync` 原有语义与项目边界不变。

## CLI 契约与受影响范围

新增顶层命令组与子命令：

```bash
aiw rules generate [--source <dir>] [--profile <name>] [--sections <id,id>] [-o|--output <file>] [--placement <head|tail>] [--max-tokens <n>] [--tokenizer <o200k_base|cl100k_base>] [--json]
aiw rules check [--source <dir>] [--profile <name>] [--sections <id,id>] [-o|--output <file>] [--placement <head|tail>] [--max-tokens <n>] [--tokenizer <o200k_base|cl100k_base>] [--fix] [--json]
```

- **运行位置**：无需 `aiw.yaml`、`AIW_HOME` 或 Git 仓库。`--source` 默认取当前调用目录（服从全局 `-C` / `--cwd`），可指向包含 `rules/config.yaml` 的仓库根目录或直接包含 `config.yaml` 的 `rules` 目录；`-o` / `--output` 默认 `./AGENTS.md`（相对当前调用目录解析）。
- **配置与选择规则**：
  - `config.yaml` 要求 `version: 1`、可选 `defaults`（仅允许 `profile`、`placement`、`max_tokens`、`tokenizer`）与必填映射 `profiles`（每项仅允许可选 `sections`）。严格拒绝未知 YAML 字段与重复映射键。
  - 模块 ID 必须匹配 `^[a-z][a-z0-9-]*$`。profile 未配置 `sections` 或配置为 `["*"]` 时按可用模块文件名字典序排列；显式数组按数组声明顺序排列。
  - `--sections` 仅在所选 profile 允许集合内筛选，不重排 config 顺序；空值、未知模块、重复模块、混合通配符（如 `*,a`）或超出当前 profile 的模块均报错退出。
- **输出格式与退出码契约**：
  - 默认输出简洁单行人类可读摘要；传入 `--json` 时输出与原 `rules.mjs` 完全兼容的结构化 JSON：`{status, profile, sections, placement, output, resolvedOutput, tokenizer, tokens, maxTokens, drift, updated}`。
  - `aiw rules` 退出码：`0` 表示正常（含 `--help`、无漂移或已生成/修复）；`1` 表示 `aiw rules check`（未带 `--fix`）检测到内容漂移或目标文件缺失；`2` 表示参数错误（含 `generate --fix`）、配置/YAML 错误、模块或标记损坏、软链违规或超出 Token 预算。其他既有 `aiw` 子命令保持原有退出码 `1` 语义。
- **动态补全**：为 `--source`、`--output`、`--placement`、`--tokenizer`、`--profile`（按当前 `--source` 解析 `config.yaml`）与 `--sections`（按当前 profile 候选集）提供 Cobra Shell 补全。
- **受影响文件**：`cmd/aiw/main.go`、`internal/aiw/cli.go`、`internal/aiw/completion.go`、新增 `internal/aiw/rules.go` 与 `internal/aiw/rules_test.go`、`go.mod` / `go.sum`、`AGENTS.md`、`docs/development.md`、`README.md`、`HANDOFF.md`。

## 托管合成、离线预算与数据安全边界

- **托管块合成（原位槽位复用）**：
  - 托管标记严格为 `<managed-section-start:<id>>\n<body...>\n</managed-section-end:<id>>`，不按通用 XML 解析，与项目级 `<!-- aiw:start -->` 互不干扰。
  - 已有托管槽原位替换为新顺序中的对应块，多出的旧槽清空（切换窄 profile 时自动移除过期托管块，保留夹在块间的自定义文本），新增块按 `placement`（默认 `tail`，可选 `head`）插入，首部插入保留 UTF-8 BOM（`\uFEFF`）。块外前缀、后缀、间隔文本及原有换行字节保持原样；重复执行完全幂等。
  - 标记未闭合、错配、嵌套、重复、模块名非法或残缺标记均拒绝写入。
- **UTF-8 与输入安全**：
  - 配置文件、模块文件与已存在的目标输出文件均须为合法 UTF-8 文本；包含非法 UTF-8 字节的目标文件直接报错，绝不覆盖改写。
  - `sections` 目录及所选 `.md` 模块文件必须为真实目录与常规文件，拒绝符号链接；模块正文将 `\r\n` 归一为 `\n` 并去除尾部空白，空正文或包含保留标记字面量的模块报错拒绝。
  - 输出目标禁止指向 `config.yaml`、`sections/` 目录或其下任意源文件。
- **输出软链接与并发安全原子写入**：
  - 与项目级 `aiw agents sync` 不同，全局客户端入口（如 `~/.codex/AGENTS.md`、`~/.gemini/AGENTS.md`）常为指向生成快照的符号链接：`aiw rules` 遇到已存在的有效输出软链接时，解析并更新其真实目标文件、保留软链接本身与目标文件权限；遇到悬空（dangling）输出软链接或非常规文件目标时拒绝写入。
  - 写入前与重命名前二次核对输出目标路径、存在性与原文内容，若期间发生并发修改则中止报错；通过同目录独占临时文件写入、`fsync` 后原子 `rename` 替换。
- **离线 Token 预算**：
  - 内置离线 `o200k_base` 与 `cl100k_base` BPE 词表，不发起网络请求、不调用任何模型。
  - 预算计数覆盖完整渲染结果（含标题、托管标记、换行及未托管自定义文本）；超出 `max_tokens`（默认 `config.yaml` 配置，缺省 `2000`）时返回退出码 `2`，不截断、不删改未托管文本、不写盘。

## 兼容与迁移方式

- `aiw agents sync`、`aiw init`、`aiw doctor` 及全部 `repo` / `change` / `workspace` 命令行为保持不变。
- 原有使用 `node scripts/rules.mjs` 的规则仓库无需修改 `rules/config.yaml`、`rules/sections/*.md` 或已有生成快照，可直接切换为 `aiw rules generate` 与 `aiw rules check`（需要 JSON 时加 `--json`）。

## 验收方法

1. 单测与集成测试覆盖：`head` / `tail` 首次插入与幂等性、BOM 与特殊外部空白保留、缺省与 `*` 字典序、显式顺序与 `--sections` 过滤保序、跨 profile 模块拦截、窄 profile 移除旧块且保留块间自定义文本、未知/重复/非法配置与重复 YAML 键拦截、各类损坏标记 fail-closed、非法 UTF-8 保护、离线 `o200k_base` / `cl100k_base` 精确计数与超预算拒写、有效输出软链跟随与权限保留、悬空软链与覆盖源文件拦截、`check` 只读退出码 `1`、`check --fix` 修复与参数错误退出码 `2`、Cobra 动态补全。
2. 执行 `go test -race -timeout 5m ./...`、`go vet ./...`、`scripts/build-release.sh` 及生成补全脚本的 `zsh -n` / `bash -n` 语法校验。
3. 在本机真实全局规则仓库 `~/.config-repo` 上对比 `aiw rules check --json` 与原 `node scripts/rules.mjs check` 在 `default`、`codex`、`agy` 三个 profile 下的输出，确认零漂移且离线 Token 计数完全一致。
