# Security Policy

## 支持版本

AIW 当前处于 `0.x` 快速演进阶段，安全修复仅针对最新次版本发布。

| 版本 | 安全支持 |
| --- | --- |
| 最新 `0.x` | 支持 |
| 更早版本 | 不再维护，请升级至最新版本 |

## 安全设计边界

AIW 在跨仓工作流和分发链路中遵循以下默认安全原则：

1. **零 `postinstall` 分发**：npm 包 `@chlrc/aiw` 通过 `optionalDependencies` 分发静态编译的平台二进制，安装期不执行任何下载或自定义脚本，兼容 `--ignore-scripts`。
2. **凭据防护**：
   - `aiw.yaml` 拒绝在 HTTP(S) `remote` 中携带用户名或令牌；`--verbose` 与 `repo list --json` 对 URL 凭据脱敏。
   - `aiw context` 在写入和归档阶段扫描常见凭据模式，拒绝将密钥/令牌写入活跃上下文或 ZIP 归档（`archive --force` 亦不能绕过安全检查）。
3. **非破坏性隔离**：
   - 不修改被登记的原本地业务 checkout。
   - 删除业务 worktree 前校验归属路径、Git common dir、远端同名分支一致性与未提交/未跟踪改动。
   - 托管写入（`AGENTS.md`、`aiw.code-workspace`、`aiw rules`）拒绝覆盖符号链接或格式损坏的标记区块，并使用同目录原子替换。
4. **可验证构建**：GitHub Release 提供版本化归档与 `checksums.txt`；容器 `.aiw/bootstrap-aiw.sh` 仅接受 HTTPS 与显式 64 位 SHA-256 校验，拒绝 `dev` 或动态 `latest`。

## 漏洞报告

如果你发现安全漏洞（例如路径穿越、命令注入、凭据泄露、校验绕过或供应链问题），**请勿直接提交公开 Issue**。

请通过以下方式私下联系维护者：

- GitHub Security Advisories：<https://github.com/KiritoKing/aiw-cli/security/advisories/new>
- 邮件：`kiritoclzh@gmail.com`

报告时请尽量包含：受影响版本、复现步骤或 PoC、潜在影响范围与建议修复思路。我们会在确认后尽快评估并同步修复进展。
