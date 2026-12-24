# AIW 文档中心

欢迎来到 AIW 文档中心。文档按**使用角色**与**核心模块**分层组织，既面向人类开发者阅读，也为 AI Agent 提供结构化参考。

## 1. 新手入门

- [产品总览（中文）](../README.md) · [Overview (English)](../README.en.md)
- [10 分钟快速上手](./guides/quickstart.md) — 安装、初始化 Agent Repo、登记业务仓、物化与关闭完整流程

## 2. 三大核心能力指南

- [多仓工作流组织](./guides/multi-repo-workflow.md) — `全集 → 需求子集 → 物化 → 初始化 → 回收` 流水线、生命周期脚本、故障修复、VS Code 多仓工作区与安全关闭
- [Agent Repo 组织与 Change Context](./guides/agent-repo.md) — 按业务域聚合仓库、托管 `AGENTS.md`、内置 Skills、渐进式 L0/L1/L2 上下文记录/召回、反哺筛选与不可变 ZIP 归档
- [全局规则维护（Segments → Compose → Link）](./guides/global-rules.md) — 规则片段化拆分、多 Harness Profile 组装、Token 预算检查、软链透写与 CI 漂移门禁

## 3. 面向 AI 开发者与控制面集成

- [AI 索引 (`llms.txt`)](../llms.txt) — 单文件机器可读速查入口
- [AI 与控制面集成指南](./guides/ai-integration.md) — JSON 契约、非交互约定、退出码、并发锁语义、控制面接入与内置 Skills
- [仓库 Agent 开发规范 (`AGENTS.md`)](../AGENTS.md) — 在本仓库开发 AIW 时的边界与验证清单

## 4. 参考手册

- [CLI 命令参考](./reference/cli.md) — 完整命令树、参数、JSON 字段定义、退出码与 Shell Tab 补全
- [配置 Schema 与环境变量参考](./reference/configuration.md) — `aiw.yaml`、`.aiw/change.yaml`、`rules/config.yaml`、`.aiw/aiw-toolchain.env` 与本机 `AIW_HOME` 布局

## 5. 架构演进与贡献

- [当前开发上下文 (`docs/development.md`)](./development.md) — 现行实现架构、重大变更事前文档与交接约定
- [贡献指南 (`CONTRIBUTING.md`)](../CONTRIBUTING.md) · [版本历史 (`CHANGELOG.md`)](../CHANGELOG.md) · [安全策略 (`SECURITY.md`)](../SECURITY.md)

### 带日期设计记录（只读历史与最新演进）

> 既有带日期的设计记录按时间归档、不回写；判断现行行为请以源码、测试和本目录现行指南/参考手册为准。

| 日期 | 设计记录 |
| --- | --- |
| 2026-12-24 | [会话归档与统一 Skill 整合](./2026-12-24-archive-session-unified.md) |
| 2026-12-22 | [原生内置 `aiw-archive-session` Skill（ADR 沉淀与通用 Harness 会话归档）](./2026-12-22-archive-session-skill.md) |
| 2026-12-14 | [从 Change Context 导出交接摘要](./2026-12-14-context-handoff.md) |
| 2026-12-01 | [开源产品化规范与 npm/npx 分发架构](./2026-12-01-oss-and-npm-distribution.md) |
| 2026-11-30 | [Opt-In Change Context](./2026-11-30-change-context.md) |
| 2026-11-21 | [模块化 AGENTS.md 规则同步](./2026-11-21-rules-sync.md) |
| 2026-11-20 | [CLI 现代化与 Worktree 生命周期修复](./2026-11-20-cli-modernization-and-lifecycle-fix.md) |
| 2026-11-17 | [VS Code 多仓工作区同步](./2026-11-17-vscode-workspace-sync.md) |
| 2026-09-20 | [可复现发布流水线](./2026-09-20-release-pipeline.md) · [Agent Context 与交付边界](./2026-09-20-agent-context-and-delivery.md) · [Repo Metadata 扩展](./2026-09-20-repo-metadata-extension.md) |
