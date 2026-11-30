# AIW Handoff

2026-11-30 · v0.3.0 Opt-In Change Context

## 实现

- 新增 `aiw context` 的启用、初始化、渐进召回、结构化记录、重建、体检、反哺候选及 ZIP 归档。配置默认关闭，可通过 `init --with-context` 或 `context enable` 开启。设计见 [Opt-In Change Context](docs/2026-11-30-change-context.md)。
- 存储沿用 Python 过渡版 schema v1。缺失的决策耐久度按 `change_only` 处理，已有仓库切片与时间线可继续使用。L0 使用精确 `o200k_base` 检查 Token 预算，按配置收敛明细。切换后由 Go 命令统一写入，旧脚本未接入本机 Context 锁。
- Context 锁协调 CLI 并发写入。凭据检查覆盖输入和活跃目录，`archive --force` 也必须通过安全检查。ZIP 以固定成员元数据生成，校验成功后清理活跃区。未归档状态进入 `change close` 门禁，`doctor` 统一报告规则、Skill、路径和存储健康。

## 验证

- `go test -race -timeout 5m ./...`、`go vet ./...` 和 `git diff --check` 通过。
- `AIW_VERSION=v0.3.0 scripts/build-release.sh` 构建 macOS 与 Linux 的 arm64、amd64 产物。macOS arm64 真实二进制验证版本、命令帮助、自带 Skill、初始化、记录、体检、召回、候选筛选、ZIP 和清理，其他三个产物核对文件架构。
- 用同一 macOS arm64 二进制在实际 Python v1 数据的独立副本上重建视图、读取生效决策和原有时间线，再追加新记录并回读。数据中有三条存量仓摘要超过默认 80 字符，原文保留，`check` 按新上限准确报出。

## 交接

- 本次交付停在 AIW 本地工作区。远端 Release、真实社区 Skill 分发和现有 Agent Repo 升级由后续发布流程验证。
