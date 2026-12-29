# AIW Handoff

2026-12-29 · npm Trusted Publishing

- `publish-npm` uses Node 24, checks for npm >= 11.5.1 and authenticates through GitHub Actions OIDC. The existing packaging and provenance commands are unchanged; `setup-node` no longer writes token-based registry configuration.
- Local YAML and version-guard checks, Node wrapper tests (9/9), `go test ./...`, `go vet ./...` and four-platform release build passed. A mocked npm executable verified five-package order, repository metadata, inherited environment and `--provenance` without publishing.
- The main npm package exists; the four platform packages returned 404 on 2026-12-29. Their initial manual publication and Trusted Publisher configuration for all five packages are still required. OIDC exchange and actual publication were not tested.

2026-12-24 · v1.0.0 unified Skill, lint and session archive integration (#5 into #6)

## Scope

- Preserve both PR histories through a normal merge. The single `aiw` Skill includes on-demand `references/archive-session.md`, with ADR and milestone recording, successful `context check` (`status: ok`) and reversible Harness session archive. Context remains opt-in, and Change-level ZIP archival is separate. See [integration design](docs/2026-12-24-archive-session-unified.md) and [migration guide](docs/guides/agent-repo.md#v100-skill-迁移).
- The old independent Skill directories and existing Context v1 data remain compatible and are preserved during migration. Doctor warns about a missing archive reference, and the community installer checks that all four references are present. The bundled fallback preserves custom files.
- Offline `aiw lint` remains P0/P1 and read-only by default. Its credential scanner accepts environment references while retaining literal and signature detection; `--fix` is limited to the managed AGENTS block.
- `aiw rules` remains compatibility-frozen. Main and platform npm packages are pinned to 1.0.0; the tag-gated release trigger is unchanged.

## Local verification

- `go test ./...` PASS (434.659s with system Git; final tree rerun 172.521s with Command Line Tools Git). `go test -race -timeout 5m ./...` initially timed out in a lifecycle Git subprocess at the suite's 5-minute limit; rerun with Command Line Tools Git on PATH and `AIW_GIT` PASS (206.213s). `go vet ./...` PASS.
- Node wrapper tests PASS 9/9. `AIW_VERSION=v1.0.0 scripts/build-release.sh` PASS for four targets; five npm tarballs, exact optional dependencies, zero install hooks, dry-run publish and native macOS arm64 offline `--ignore-scripts` installation/version/help PASS.
- Historical fixture files verified byte-for-byte against `1dd88aa1158dcd688821041d6f26dad3e5836c65`, the parent of PR #5. Automated migration covers bundled and community-fallback installation, repeated enable, original Skill bytes, active Context, user rules, doctor warn-to-pass, and `status: ok`. The actual old binary built from that commit also initialized a legacy project and migrated successfully with the new binary. New default/opt-in projects, literal credential rejection and environment-reference lint fix PASS.
- Relative documentation links and staged diff checks PASS. No live Harness session archive was invoked in testing.

## Remaining validation at commit time

- Linux x64 package smoke is covered by PR CI; native Linux arm64/Darwin x64 execution and registry installation are pending.
- Release is a separate, tag-gated operation. No tag or actual npm publication is included in this delivery.
