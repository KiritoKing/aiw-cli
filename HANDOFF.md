# AIW Handoff

2026-11-21 · 分板块 AGENTS.md 规则同步

## 实现

- 新增 `aiw rules generate` 和 `aiw rules check [--fix]`。支持规则源、profile、节筛选、输出路径、插入位置、离线 Token 预算和 JSON，并可从 Cobra 动态补全。事前设计见 [分板块规则同步](docs/2026-11-21-rules-sync.md)。
- 使用严格 YAML 和 UTF-8 检查，复用现有托管槽位并保留外围字节。写入保留有效输出软链和目标权限，同目录并发写由目录锁协调，替换前重新检查原文和文件身份。
- `go.mod` 保持 `go 1.22`。`github.com/tiktoken-go/tokenizer v0.4.0` 内置两种词表。

## 验证

- `go test -race -timeout 5m ./...` 通过，`internal/aiw` 用时 70.461 秒。`go vet ./...` 和 `git diff --check` 通过。
- `scripts/build-release.sh` 成功交叉构建 macOS 和 Linux 的 arm64、amd64 产物。macOS arm64 产物通过真实子进程退出码 0、1、2 和 stdout/stderr 校验，生成的补全脚本通过 `zsh -n` 和 `bash -n`。另用 Go 1.22.12 外部链接构建 macOS arm64 并执行 `rules --help`。
- 在真实规则仓对三份快照执行只读检查。下表每行的完整 JSON 与 Node 基准一致，配置、模块和快照的 SHA-256 校验通过。

| Profile | Tokenizer | Tokens | 对账预算 | Status | Drift | 原预算退出码 |
| --- | --- | ---: | ---: | --- | --- | ---: |
| default | o200k_base | 995 | 2100 | ok | false | 0 |
| default | cl100k_base | 1320 | 2100 | ok | false | 0 |
| codex | o200k_base | 2096 | 2100 | ok | false | 0 |
| codex | cl100k_base | 2805 | 3000 | ok | false | 2 |
| agy | o200k_base | 2100 | 2100 | ok | false | 0 |
| agy | cl100k_base | 2729 | 3000 | ok | false | 2 |

`codex` 和 `agy` 用 `cl100k_base` 均超过仓库预算 2100，Go 与 Node 均退出 2。仅对这两组只读检查传入 `--max-tokens 3000` 以比对完整 JSON。

## 交接

- 本机 `/Users/bytedance/.local/bin/aiw`（`dev`）与 `/Users/bytedance/.oh-my-zsh/custom/completions/_aiw` 已更新为当前包含 `aiw rules` 的构建产物；`~/.config-repo` 的 `package.json`、`README.md` 与 `~/.agents/skills/global-agents-maintenance/SKILL.md` 已切换为 `aiw rules` 入口并保持原快照零漂移。
- 按本次授权范围，源码留在工作区未提交、未推送，未打新 Git tag 发布远端 Release，SSH 开发机 `cjadk-go-dev` 仍保持 `v0.2.0`。本轮执行了本机 macOS arm64 产物，其余三个目标平台仅完成交叉构建。
