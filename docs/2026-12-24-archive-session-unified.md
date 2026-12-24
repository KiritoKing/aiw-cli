# 会话归档与统一 Skill 整合

PR #5 提供单会话 ADR 与里程碑沉淀、Context 校验和 Harness 可逆软归档协议。PR #6 将所有 Skill 入口合并为 `aiw`。本次以 #6 的统一架构交付，并通过普通 merge 保留两条历史。

- 归档协议放入 `skills/aiw/references/archive-session.md`，从统一入口及 Context reference 按需加载；完整保留单会话与 Change ZIP 归档的边界、目标验证、失败门禁、自归档中断纪律及安全降级。统一 Skill 的元数据与 Go embed 保留唯一入口。
- `context.enabled` 仍是运行 Context 命令和会话归档协议的前提。安装器随统一 Skill 校验归档 reference。旧版独立 Skill 目录（含已经安装的归档 Skill）不参与新目录的冲突判断，不修改其字节。旧项目可通过 `context enable` 补装；已有统一目录中的不同内容仍由用户安装器处理。`doctor` 对启用 Context 的项目报告归档 reference 缺失警告，兼容旧 `context-skill` 检查。
- 校验门禁要求命令成功且 JSON `status == "ok"`。凭据扫描排除完整的环境变量引用，保留其他匹配及独立的真实凭据特征检查。
- 验收：从 #5 的父提交真实 Skill 快照迁移，验证原文件、活动 Context 和用户规则保留；测试无 Node、社区安装失败回退以及社区安装契约；新装验证唯一 Skill、Context opt-in、doctor 警告恢复、冲突保护，模拟引用与合成凭据验证 lint 修复和阻断。运行仓库 Go、vet、跨平台构建及 npm 测试。
