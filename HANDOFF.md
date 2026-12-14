# AIW Handoff

2026-12-14 · Change Context 交接摘要

## 已实现

`aiw context handoff` 在 Context 锁内读取并校验活跃的 v1 记录，从同一份数据生成 Markdown 或 JSON。默认给出需求、仓库进度、开放事项、生效决策和验证依据。`--next` 只补充当前导出，`--live` 复用 `change status` 的就绪与改动统计。技能和启用 Context 时的托管规则已同步。设计见[交接摘要](docs/2026-12-14-context-handoff.md)。

## 已验证

- `go test ./...`、`go test -race -timeout 5m ./...`、`go vet ./...` 和 `git diff --check` 通过。用临时 Git 仓验证了两仓物化前后、根仓与业务仓改动、分支不匹配、结构损坏、凭据拒绝、内容筛选和导出前后文件一致。
- `scripts/build-release.sh` 已构建 macOS 和 Linux 的 arm64、amd64 产物。macOS arm64 二进制实测内置技能、记录、体检、交接、按 ID 复查和重复导出。其余三个产物已核对架构。

## 后续

本次未发布 CLI 或验证社区技能分发。合入后按现有发布流程处理。旧客户端可组合使用 `context brief` 和 `context recall`。分享前仍需核对自由文本的受众范围。
