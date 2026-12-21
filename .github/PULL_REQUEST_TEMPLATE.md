## 变更摘要

<!-- 简明说明本次 PR 解决了什么问题或新增了什么能力 -->

## 关联文档 / Issue

- 设计记录（如涉及重大变更，请按 `docs/development.md` 先新增带日期的 `docs/YYYY-MM-DD-*.md`）：
- 关联 Issue：

## 验证清单

- [ ] `go test -race -timeout 5m ./...` 通过
- [ ] `go vet ./...` 通过
- [ ] `node --test npm/aiw/test/*.test.mjs` 通过（如涉及 npm 分发）
- [ ] `scripts/build-release.sh` 通过（如涉及构建或发布）
- [ ] 面向用户的行为变更已同步更新 `README.md` / `docs/`
- [ ] 已更新根目录 `HANDOFF.md`（仅保留当前活动交接上下文）
- [ ] 未回写既有的带日期历史设计记录，也未包含凭据或个人本机路径
