# 配置 Schema 与环境变量参考

本文档完整列出 AIW 的所有配置文件 Schema、本机数据目录结构及环境变量。所有 YAML 配置均采用严格解析，**未知字段会直接报错**（`repos.<name>.metadata` 除外）。

## 1. Agent Repo 清单：`aiw.yaml`

位于 Agent Repo 根目录，提交到 Git，**禁止包含个人本机路径或 HTTP(S) URL 凭据**。

```yaml
version: 1                        # 必填，当前固定为 1
name: account-stack               # 必填，Agent Repo 项目名称
base: main                        # 必填，Agent Repo 默认基线分支

repos:                            # 必填，业务仓库全集（键名为仓库 ID，物化至 repos/<name>）
  web:
    remote: git@github.com:example/web.git   # 必填，HTTP(S) 禁止携带用户名/令牌
    base: main                               # 必填，该业务仓基线分支
    metadata:                                # 可选，自由扩展，随 repo list --json 返回
      description: Customer web application
      tags: [frontend]
    setup:                                   # 可选，物化后在业务 worktree 内直接 exec（不经 shell）
      command: ./scripts/aiw-setup.sh
      args: []
    cleanup:                                 # 可选，移除或关闭前在业务 worktree 内直接 exec
      command: ./scripts/aiw-cleanup.sh
      args: []

vscode:                           # 可选，VS Code 多仓工作区配置
  autoSync: true                  # 默认 true；设为 false 仅关闭自动同步，aiw workspace sync 仍可用

context:                          # 可选，渐进式 Change Context 配置（默认关闭）
  enabled: false                  # 设为 true 开启 aiw context 命令集
  indexMaxTokens: 1000            # 默认 1000，非负整数（o200k_base）
  indexMaxBytes: 4800             # 默认 4800，非负整数
  repoSummaryMaxRunes: 80         # 默认 80，非负整数
  docsDirs: [docs]                # 默认 [docs]，相对 Agent Repo 根目录，不得越界
  archiveDir: .aiw/archive        # 默认 .aiw/archive，不得落入活跃上下文或 .git
  closeGate: true                 # 默认 true，存在未归档 state.json 时阻止 change close
```

## 2. Change 选仓清单：`.aiw/change.yaml`

位于控制面创建的 Change worktree 内，声明本次需求要物化的业务仓子集。每个仓库名必须存在于当前 `aiw.yaml` 的 `repos` 中。

```yaml
version: 1
repos:
  - web
  - api
```

## 3. 全局规则配置：`rules/config.yaml`

`aiw rules` 会优先从 `<--source>/rules/config.yaml` 加载，若不存在则回退读取 `<--source>/config.yaml`。片段文件须位于同级 `sections/<id>.md`（`<id>` 匹配 `^[a-z][a-z0-9-]*$`）。

```yaml
version: 1                        # 必填，固定为 1
defaults:                         # 可选，命令行未指定对应标志时生效
  profile: default                # 默认 default
  placement: tail                 # 新增托管槽位插入位置：head 或 tail（默认 tail）
  max_tokens: 2000                # 正整数，整份输出快照的 Token 上限（默认 2000）
  tokenizer: o200k_base           # 离线编码：o200k_base 或 cl100k_base（默认 o200k_base）
profiles:                         # 必填，至少定义一个 profile
  default:
    sections: ["*"]               # ["*"] 表示按片段名升序包含全部片段
  codex:
    sections: [security, execution, codex]
```

## 4. 无 Node 容器版本锁：`.aiw/aiw-toolchain.env`

由 `aiw init` 生成，配合同目录 `.aiw/bootstrap-aiw.sh` 使用。示例中的 v1.0.0 需在对应制品正式发布后使用。未填写合法 HTTPS 地址、64 位 SHA-256 或 `AIW_VERSION="dev"` 时，bootstrap 会在发起网络请求前直接报错退出。

```bash
AIW_VERSION="v1.0.0"
AIW_ARTIFACT_BASE_URL="https://artifacts.example.com/aiw/v1.0.0"
AIW_SHA256_DARWIN_ARM64="<64-hex-sha256>"
AIW_SHA256_DARWIN_AMD64="<64-hex-sha256>"
AIW_SHA256_LINUX_ARM64="<64-hex-sha256>"
AIW_SHA256_LINUX_AMD64="<64-hex-sha256>"
```

> 若开发环境具备 Node.js 18+，推荐直接在 `package.json` 的 `devDependencies` 中锁定 `@chlrc/aiw` 精确版本，无需手工维护上述 4 个 SHA-256。

## 5. 本机数据目录：`AIW_HOME`

默认为 `~/.local/share/aiw`，全部属于本机私有状态，不提交到 Git：

```text
~/.local/share/aiw/
├── registry.json                 # 本机已登记业务仓映射（canonical remote -> source & store）
├── registry.lock                 # 仓库登记/同步文件锁
├── stores/<hash>.git/            # 独立 bare Git 仓库（原本地 checkout 零修改）
├── worktrees/<project>/<branch>/<repo>/   # AIW 管理的业务 worktree
├── changes/<project>/<branch>.json        # Change 阶段、基线 SHA 与生命周期状态
└── locks/                        # Change / Context 本机文件锁
```

## 6. 环境变量一览

### 运行时环境变量

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `AIW_HOME` | `~/.local/share/aiw` | 覆盖 AIW 本机数据目录（store、worktree、索引与锁） |
| `AIW_GIT` | `git`（从 `PATH` 查找） | 指定 Git 可执行文件路径 |
| `AIW_BINARY_PATH` | 未设置 | `@chlrc/aiw` npm 启动器专用：直接指定本地 Go 二进制路径，绕过 `optionalDependencies` 解析 |
| `AIW_BIN_DIR` | `~/.local/bin` / `$XDG_BIN_HOME` | `.aiw/bootstrap-aiw.sh` 安装目标目录 |
| `NO_COLOR` | 未设置 | 非空时禁用终端颜色输出 |
| `CI` | 未设置 | 非空时自动禁用交互式提示 |

### 生命周期脚本注入环境变量（只读）

AIW 执行逐仓 `setup` / `cleanup` 脚本时自动注入：

- `AIW_CHANGE_ROOT`、`AIW_CHANGE_BRANCH`、`AIW_REPO_NAME`、`AIW_REPO_PATH`
- `AIW_LIFECYCLE_ACTION`（`setup` 或 `cleanup`）
- `AIW_LIFECYCLE_ACTIVE=1`（防止递归调用 `aiw change *`）

### 构建与打包环境变量（维护者）

- `AIW_VERSION`：`scripts/build-release.sh` 注入的二进制版本（默认 `dev`）
- `AIW_DIST_DIR`：`scripts/build-release.sh` 与 `scripts/package-npm.mjs` 的二进制产物目录（默认 `<repo>/dist`）
- `AIW_NPM_VERSION`：`scripts/package-npm.mjs` 的 npm 版本号缺省输入
