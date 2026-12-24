# AIW Handoff

2026-12-24 · v1.0.0 release candidate / Agent Repo lint / unified Skill

## Scope

- Breaking change: the distribution and discovery names `aiw-init`, `aiw-reference` and `aiw-context` converge on the unified `aiw` Skill. See the [migration guide](docs/guides/agent-repo.md#v100-skill-迁移).
- Existing installed Skill files and user changes are preserved. Agent Repo Context v1 data, existing CLI commands and the opt-in behavior remain compatible.
- `aiw lint` adds an offline, read-only default hygiene gate with P0 blocking, P1 advisory findings and an explicit, guarded `--fix` for AIW's AGENTS.md block. The full contract is in the [design record](docs/2026-12-24-lint-and-skill-slim.md).
- `aiw rules` retains its compatibility contract while global-rule maintenance can migrate to `sync-ai-context rules generate/check`. Use one writer per snapshot; retirement requires dual-end acceptance and at least one compatibility release.
- Main and four platform npm packages are pinned to 1.0.0, using optionalDependencies with no installation scripts. The existing tag-gated release mechanism is preserved.

## Verification

- `go test ./...` and `go test -race -timeout 5m ./...` passed; `go vet ./...` passed.
- Node wrapper suite passed 9/9. `AIW_VERSION=v1.0.0 scripts/build-release.sh` cross-built all four targets; `node scripts/package-npm.mjs --version v1.0.0 --pack` created five tarballs. Publish dry-run and SHA-256 verification passed.
- macOS arm64 installed local tarballs with `npm install --ignore-scripts --offline`. Version, lint exit codes 0/1, fix/idempotence, unified Skill fallback and legacy rules exit code 2 passed.
- Offline o200k_base counts for automatically loaded Skill entrypoints fell from 1846 to 305 by default and from 2403 to 305 with Context. Managed AGENTS blocks fell from 238 to 153 and 447 to 210 tokens respectively. References remain available on demand.
- The v1.0.0 candidate is intended for review; registry publication and release tagging are separate actions.

## Remaining checks

- PR CI, official Release and npm publication, registry installation, and execution on the other target platforms.
- Migrate existing Skill consumers through their own installer and validate the new entrypoint before removing old locally installed files.
