package aiw

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

func runChangeContextCLI(root string, args ...string) (string, error) {
	var out bytes.Buffer
	err := RunWithIO(context.Background(), args, IO{
		Cwd: root, In: strings.NewReader(""), Out: &out, ErrOut: io.Discard,
	})
	return out.String(), err
}

func contextCLI(t *testing.T, root string, args ...string) string {
	t.Helper()
	out, err := runChangeContextCLI(root, args...)
	if err != nil {
		t.Fatalf("aiw %v failed: %v\n%s", args, err, out)
	}
	return out
}

func contextCLIFails(t *testing.T, root, expected string, args ...string) string {
	t.Helper()
	out, err := runChangeContextCLI(root, args...)
	if err == nil || !strings.Contains(err.Error()+"\n"+out, expected) {
		t.Fatalf("aiw %v expected %q error, got %v\n%s", args, expected, err, out)
	}
	return out
}

func readContextFixture(t *testing.T, root, rel string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, rel))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func writeContextFixture(t *testing.T, root, rel, data string) {
	t.Helper()
	path := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0644); err != nil {
		t.Fatal(err)
	}
}

func decodeContextResult[T any](t *testing.T, raw string) T {
	t.Helper()
	var d T
	if err := json.Unmarshal([]byte(raw), &d); err != nil {
		t.Fatalf("invalid result: %v\n%s", err, raw)
	}
	return d
}

func contextProjectFixture(t *testing.T, flags ...string) string {
	t.Helper()
	isolateGitConfig(t)
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("Git unavailable")
	}
	t.Setenv("AIW_GIT", git)
	t.Setenv("PATH", t.TempDir())
	base := t.TempDir()
	t.Setenv("AIW_HOME", filepath.Join(base, "home"))
	root := filepath.Join(base, "agent")
	contextCLI(t, base, append([]string{"init", root}, flags...)...)
	return root
}

func TestChangeContextOptInAndSkill(t *testing.T) {
	root := contextProjectFixture(t)
	config := readContextFixture(t, root, "aiw.yaml")
	agents := readContextFixture(t, root, "AGENTS.md")
	if bytes.Contains(config, []byte("context:")) || bytes.Contains(agents, []byte("aiw context brief")) {
		t.Fatal("default init enabled context")
	}
	for _, name := range []string{"aiw-init", "aiw-reference", "aiw-context", "aiw-archive-session"} {
		if _, err := os.Stat(filepath.Join(root, ".agents/skills", name)); !os.IsNotExist(err) {
			t.Fatalf("default init installed legacy skill %s: %v", name, err)
		}
	}
	archiveReference := ".agents/skills/aiw/references/archive-session.md"
	if !bytes.Contains(readContextFixture(t, root, archiveReference), []byte("JSON `status` is `ok`")) {
		t.Fatal("default unified skill missing archive protocol or correct gate")
	}
	for _, args := range [][]string{
		{"init"}, {"brief"}, {"recall", "--archives"}, {"record", "note", "--summary", "note"},
		{"rebuild"}, {"check"}, {"promote-candidates"}, {"archive"},
	} {
		contextCLIFails(t, root, "aiw context enable", append([]string{"context"}, args...)...)
	}
	if !strings.Contains(contextCLI(t, root, "doctor", "--json"), "disabled; opt-in via context.enabled: true") {
		t.Fatal("doctor did not report disabled context")
	}

	writeContextFixture(t, root, "aiw.yaml", string(config)+"\n# Team settings\ncontext:\n  indexMaxBytes: 6400 # allow a larger brief\n  closeGate: false\n")
	writeContextFixture(t, root, "AGENTS.md", "Team guideline.\n\n"+string(agents))
	first := decodeContextResult[map[string]any](t, contextCLI(t, root, "context", "--json", "enable"))
	if first["enabled"] != true {
		t.Fatalf("wrong opt-in result: %v", first)
	}
	updated := readContextFixture(t, root, "aiw.yaml")
	if !bytes.Contains(updated, []byte("6400 # allow a larger brief")) || !bytes.Contains(updated, []byte("enabled: true")) {
		t.Fatalf("enable failed to preserve config: %s", updated)
	}
	if !bytes.HasPrefix(readContextFixture(t, root, "AGENTS.md"), []byte("Team guideline.")) ||
		!bytes.Contains(readContextFixture(t, root, "AGENTS.md"), []byte("aiw context brief")) ||
		!bytes.Contains(readContextFixture(t, root, "AGENTS.md"), []byte("archive-session reference")) {
		t.Fatal("managed instructions lost user content or context rule")
	}
	skill := readContextFixture(t, root, ".agents/skills/aiw/SKILL.md")
	if !bytes.Contains(skill, []byte(skillCompatibilityMarker)) {
		t.Fatal("context skill missing compatibility marker")
	}
	contextCLI(t, root, "context", "enable")
	if !bytes.Equal(updated, readContextFixture(t, root, "aiw.yaml")) {
		t.Fatal("repeated enable changed config")
	}
	skillPath := ".agents/skills/aiw/SKILL.md"
	writeContextFixture(t, root, skillPath, "user-managed skill\n")
	contextCLIFails(t, root, "conflict", "context", "enable")
	if string(readContextFixture(t, root, skillPath)) != "user-managed skill\n" {
		t.Fatal("enable overwrote a conflicting skill")
	}
	contextCLI(t, root, "context", "enable", "--skip-skills")
}

func TestArchiveSessionLegacySkillMigration(t *testing.T) {
	for _, mode := range []string{"bundled", "community-fallback"} {
		t.Run(mode, func(t *testing.T) {
			root := contextProjectFixture(t, "--with-context", "--skip-skills")
			legacy := os.DirFS("testdata/legacy-skills")
			originals := map[string][]byte{}
			if err := fs.WalkDir(legacy, ".", func(path string, entry fs.DirEntry, err error) error {
				if err != nil || entry.IsDir() || path == "README.md" {
					return err
				}
				raw, err := fs.ReadFile(legacy, path)
				if err != nil {
					return err
				}
				rel := filepath.Join(".agents", "skills", filepath.FromSlash(strings.TrimSuffix(path, ".snapshot")))
				writeContextFixture(t, root, rel, string(raw))
				originals[rel] = raw
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			if len(originals) != 5 {
				t.Fatal("incomplete historical skill snapshot")
			}
			contextCLI(t, root, "context", "init", "--title", "Legacy project")
			contextCLI(t, root, "context", "record", "note", "--summary", "Previous session")
			originalState := readContextFixture(t, root, ".aiw/context/state.json")
			originalTimeline := readContextFixture(t, root, ".aiw/context/timeline.jsonl")
			config := readContextFixture(t, root, "aiw.yaml")
			writeContextFixture(t, root, "AGENTS.md", "Team guideline.\n\n"+string(readContextFixture(t, root, "AGENTS.md")))
			assertArchiveDoctor := func(want string) {
				t.Helper()
				report := decodeContextResult[DoctorReport](t, contextCLI(t, root, "doctor", "--json"))
				if !report.OK {
					t.Fatalf("doctor failed: %+v", report)
				}
				for _, check := range report.Checks {
					if check.Name == "context-archive-session-skill" && check.Status == want {
						return
					}
				}
				t.Fatalf("expected archive check %s: %+v", want, report.Checks)
			}
			assertArchiveDoctor("warn")
			if mode == "community-fallback" {
				bin := t.TempDir()
				for _, name := range []string{"node", "npx"} {
					if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\nexit 67\n"), 0755); err != nil {
						t.Fatal(err)
					}
				}
				t.Setenv("PATH", bin)
			}
			contextCLI(t, root, "context", "enable")
			contextCLI(t, root, "context", "enable")
			assertArchiveDoctor("pass")
			if !matchesBundledSkill(root, "aiw") {
				t.Fatal("migration did not install the complete unified skill")
			}
			for rel, original := range originals {
				if !bytes.Equal(original, readContextFixture(t, root, rel)) {
					t.Fatalf("legacy skill changed: %s", rel)
				}
			}
			if !bytes.Equal(originalState, readContextFixture(t, root, ".aiw/context/state.json")) ||
				!bytes.Equal(originalTimeline, readContextFixture(t, root, ".aiw/context/timeline.jsonl")) ||
				!bytes.Equal(config, readContextFixture(t, root, "aiw.yaml")) ||
				!bytes.HasPrefix(readContextFixture(t, root, "AGENTS.md"), []byte("Team guideline.\n\n")) {
				t.Fatal("migration modified existing project or context data")
			}
			check := decodeContextResult[contextCheck](t, contextCLI(t, root, "context", "check", "--json"))
			if check.Status != "ok" {
				t.Fatalf("unexpected archive gate status: %+v", check)
			}
		})
	}
}

func TestChangeContextConfig(t *testing.T) {
	env := testEnv()
	base := "version: 1\nname: test\nbase: main\nrepos: {}\n"
	cfg, err := env.parseProject([]byte(base))
	if err != nil {
		t.Fatal(err)
	}
	defaults := cfg.Context.withDefaults()
	if defaults.Enabled || defaults.IndexMaxTokens != 1000 || defaults.IndexMaxBytes != 4800 ||
		defaults.RepoSummaryMaxRunes != 80 || !slices.Equal(defaults.DocsDirs, []string{"docs"}) ||
		defaults.ArchiveDir != ".aiw/archive" || cfg.ContextCloseGateEnabled() {
		t.Fatalf("wrong defaults: %+v", defaults)
	}
	for _, raw := range []string{
		"indexMaxTokens: -1", "indexMaxBytes: -1", "repoSummaryMaxRunes: -1", "docsDirs: [../docs]",
		"archiveDir: /tmp/archive", "archiveDir: .aiw/context/archive", "archiveDir: .git",
		"archiveDir: ''", "docsDirs: [docs/../other]", "unknown: true", "enabled: [true]",
	} {
		if _, err := env.parseProject([]byte(base + "context:\n  " + raw + "\n")); err == nil {
			t.Errorf("accepted invalid config %q", raw)
		}
	}
	cfg, err = env.parseProject([]byte(base + "context:\n  enabled: true\n  indexMaxTokens: 0\n  indexMaxBytes: 0\n  repoSummaryMaxRunes: 0\n  docsDirs: []\n  closeGate: false\n"))
	if err != nil {
		t.Fatal(err)
	}
	explicit := cfg.Context.withDefaults()
	if explicit.IndexMaxTokens != 0 || explicit.IndexMaxBytes != 0 || explicit.RepoSummaryMaxRunes != 0 ||
		len(explicit.DocsDirs) != 0 || cfg.ContextCloseGateEnabled() {
		t.Fatalf("explicit config lost: %+v", explicit)
	}
	cfg.Context.CloseGate = nil
	if !cfg.ContextCloseGateEnabled() {
		t.Fatal("enabled close gate should default on")
	}
}

func TestChangeContextRecordRecallAndCheck(t *testing.T) {
	root := contextProjectFixture(t, "--with-context")
	if _, err := os.Stat(filepath.Join(root, ".agents/skills/aiw/SKILL.md")); err != nil {
		t.Fatal(err)
	}
	contextCLI(t, root, "context", "init", "--title", "Context delivery", "--goal", "Coordinate teams", "--stage", "integration")
	rootContext := ".aiw/context/"
	state := readContextFixture(t, root, rootContext+"state.json")
	contextCLI(t, root, "context", "init")
	if !bytes.Equal(state, readContextFixture(t, root, rootContext+"state.json")) {
		t.Fatal("init reset existing metadata")
	}
	for _, full := range [][]string{
		{"meta", "--focus", "Final walkthrough"},
		{"requirement", "--id", "REQ-001", "--title", "Protocol", "--scope", "web"},
		{"requirement", "--id", "REQ-001", "--status", "done"},
		{"asset", "--kind", "doc", "--title", "Old title", "--url", "https://example.org/spec", "--scope", "web", "--tags", "contract"},
		{"asset", "--kind", "doc", "--title", "New title", "--url", "https://example.org/spec", "--tags", "contract,guide"},
		{"decision", "--id", "DEC-001", "--title", "Previous topology", "--decision", "Route through web"},
		{"decision", "--id", "DEC-002", "--title", "Shared topology", "--decision", "Route through API", "--scope", "web,api", "--rationale", "Contract review", "--source-url", "https://example.org/spec", "--supersedes", "DEC-001"},
		{"decision", "--id", "DEC-003", "--title", "Permanent rule", "--decision", "Use relative paths", "--scope", "web", "--rationale", "Verified portability", "--durability", "long_term"},
		{"decision", "--id", "DEC-004", "--title", "MR !42 pending", "--decision", "Await review", "--rationale", "Operational note", "--durability", "long_term"},
		{"decision", "--id", "DEC-005", "--title", "No evidence", "--decision", "Draft assumption", "--durability", "long_term"},
		{"open-item", "--id", "BLK-001", "--title", "Host check", "--status", "blocked", "--scope", "web"},
		{"open-item", "--id", "BLK-001", "--status", "resolved"},
		{"open-item", "--title", "Another check"},
		{"repo", "--name", "web", "--summary", strings.Repeat("字", 80), "--append-note", "Repo needle in slice"},
		{"repo", "--name", "api", "--status", "reference", "--external"},
		{"topic", "--slug", "contract", "--title", "Field contract", "--summary", "Schema overview", "--body", "# Detailed contract\nTopic needle in slice"},
		{"note", "--ref", "review", "--summary", "review complete", "--harness", "codex"},
	} {
		contextCLI(t, root, append([]string{"context", "record", "--actor", "tester"}, full...)...)
	}
	writeContextFixture(t, root, "docs/handbook.md", "Topic title\nDocs needle in handbook\n")
	writeContextFixture(t, root, ".aiw/change.yaml", "version: 1\nrepos: [web, missing]\n")
	ctx := decodeContextResult[map[string]any](t, contextCLI(t, root, "context", "recall", "--decisions", "all", "--requirements",
		"--open-items", "all", "--kind", "doc", "--repo", "web", "--topic", "contract", "--history", "--limit", "1", "--json"))
	out := fmt.Sprint(ctx)
	for _, value := range []string{"REQ-001", "New title", "DEC-002", "DEC-001", "resolved", "Repo needle", "Topic needle", "review complete", "tester", "codex"} {
		if !strings.Contains(out, value) {
			t.Errorf("recall missing %q: %s", value, out)
		}
	}
	assets := ctx["assets"].([]any)
	if len(assets) != 1 || strings.Contains(out, "Old title") || assets[0].(map[string]any)["id"] != "AST-001" {
		t.Fatalf("duplicate asset: %v", assets)
	}
	if history := ctx["history"].([]any); len(history) != 1 {
		t.Fatalf("history limit failed: %v", history)
	}
	if raw := contextCLI(t, root, "context", "recall", "--query", "needle", "--json"); !strings.Contains(raw, "Docs needle") ||
		!strings.Contains(raw, "Repo needle") || !strings.Contains(raw, "Topic needle") {
		t.Fatalf("query missed a slice: %s", raw)
	}
	if raw := contextCLI(t, root, "context", "recall", "--query", "needle", "--include-docs=false", "--json"); strings.Contains(raw, "Docs needle") {
		t.Fatalf("docs were included: %s", raw)
	}
	if raw := contextCLI(t, root, "context", "recall", "--history", "--limit", "0", "--json"); !strings.Contains(strings.ReplaceAll(raw, " ", ""), `"history":[]`) {
		t.Fatalf("zero history limit: %s", raw)
	}
	promoted := decodeContextResult[struct {
		Candidates []contextDecision `json:"candidates"`
		Redlines   []string          `json:"redlines"`
	}](t, contextCLI(t, root, "context", "promote-candidates", "--json"))
	if len(promoted.Candidates) != 2 || promoted.Candidates[0].ID != "DEC-002" || promoted.Candidates[1].ID != "DEC-003" || len(promoted.Redlines) != 5 {
		t.Fatalf("wrong promotion candidates: %+v", promoted)
	}
	index := readContextFixture(t, root, rootContext+"index.md")
	decisions := readContextFixture(t, root, rootContext+"decisions.md")
	if !bytes.Contains(index, []byte("Final walkthrough")) || !bytes.Contains(index, []byte("Reference: api")) ||
		!bytes.Contains(decisions, []byte("Superseded by: DEC-002")) {
		t.Fatalf("unexpected generated views\n%s\n%s", index, decisions)
	}
	contextCLI(t, root, "context", "rebuild")
	if !bytes.Equal(index, readContextFixture(t, root, rootContext+"index.md")) {
		t.Fatal("rebuild was not deterministic")
	}
	r := decodeContextResult[contextCheck](t, contextCLI(t, root, "context", "check", "--json"))
	wantTokens, err := countRulesTokens(string(index), "o200k_base")
	if err != nil || r.Metrics.IndexTokens != wantTokens || r.Metrics.IndexBytes != len(index) ||
		r.Status != "ok" || len(r.Warnings) != 1 || !strings.Contains(r.Warnings[0], "missing") {
		t.Fatalf("wrong check result: %+v / %v", r, err)
	}
	contextCLIFails(t, root, "exceeds o200k_base token budget", "context", "check", "--max-tokens", "0", "--json")
	contextCLIFails(t, root, "exceeds byte budget", "context", "check", "--max-bytes", "1", "--json")
	contextCLIFails(t, root, "80 Unicode runes", "context", "record", "repo", "--name", "web", "--summary", strings.Repeat("语", 81))
	contextCLIFails(t, root, "different existing decision", "context", "record", "decision", "--id", "DEC-001", "--supersedes", "DEC-001")
	contextCLIFails(t, root, "supersedes cycle", "context", "record", "decision", "--id", "DEC-001", "--supersedes", "DEC-002")
	contextCLIFails(t, root, "requires --archive", "context", "recall", "--file", "state.json")
	doctor, _ := runChangeContextCLI(root, "doctor", "--json")
	for _, part := range []string{"context-rules", "context-skill", "context-archive-session-skill", "context-store", "o200k_base"} {
		if !strings.Contains(doctor, part) {
			t.Fatalf("doctor missed %q: %s", part, doctor)
		}
	}

	writeContextFixture(t, root, rootContext+"index.md", "hand edited index\n")
	contextCLIFails(t, root, "drifted", "context", "check")
	contextCLI(t, root, "context", "rebuild")
	if !bytes.Equal(index, readContextFixture(t, root, rootContext+"index.md")) {
		t.Fatal("rebuild did not repair index drift")
	}
}

func TestChangeContextPythonSchemaCompatibility(t *testing.T) {
	root := contextProjectFixture(t, "--with-context", "--skip-skills")
	prefix := ".aiw/context/"
	writeContextFixture(t, root, prefix+"state.json", `{
  "version":1,"change_branch":"feature/context","title":"过渡项目","goal":"业务目标",
  "stage":"integration-prep","focus":"联调","updated_at":"2026-11-30T20:00:49+08:00",
  "requirements":[{"id":"REQ-001","title":"需求","detail":"保留原文","status":"in_progress","scope":"web","updated_at":"2026-11-25T17:08:38+08:00"}],
  "open_items":[{"id":"BLK-001","title":"待确认","detail":"","status":"blocked","scope":"web","updated_at":"2026-11-25T17:08:42+08:00"}],
  "repos":{"web":{"status":"ready","external":false,"role":"H5","branch":"feature/context","target_branch":"main","summary":"联调中","mr_url":"https://example.org/merge_requests/8","dev_task_url":"https://example.org/tasks/1","updated_at":"2026-11-30T20:00:49+08:00"}}
}`+"\n")
	writeContextFixture(t, root, prefix+"assets.json", `{"version":1,"items":[{"id":"AST-001","kind":"doc","title":"原方案","url":"https://example.org/spec","scope":"web","status":"active","rev":"","summary":"方案","tags":["web"],"updated_at":"2026-11-25T17:08:44+08:00"}]}`+"\n")
	writeContextFixture(t, root, prefix+"decisions.json", `{"version":1,"items":[
{"id":"DEC-001","date":"2026-11-17","status":"superseded","title":"旧结论","decision":"使用旧口径","rationale":"早期方案","scope":["cross-repo"],"supersedes":"","superseded_by":"DEC-002","source_urls":[],"updated_at":"2026-11-25T17:08:40+08:00"},
{"id":"DEC-002","date":"2026-11-18","status":"active","title":"新结论","decision":"使用新口径","rationale":"对齐结论","scope":["cross-repo"],"supersedes":"DEC-001","superseded_by":"","source_urls":["https://example.org/spec"],"updated_at":"2026-11-25T17:08:40+08:00"}]}`+"\n")
	writeContextFixture(t, root, prefix+"timeline.jsonl", `{"ts":"2026-11-25T17:08:38+08:00","actor":"agent","harness":"antigravity","kind":"requirement","ref":"REQ-001","summary":"added requirement"}`+"\n")
	writeContextFixture(t, root, prefix+"repos/web.md", "# 原仓库切片\n")
	writeContextFixture(t, root, prefix+"index.md", "# Legacy Python index\n")
	writeContextFixture(t, root, prefix+"decisions.md", "# Legacy Python decisions\n")

	contextCLI(t, root, "context", "init")
	contextCLI(t, root, "context", "check")
	contextCLI(t, root, "context", "record", "decision", "--id", "DEC-002", "--rationale", "可复核的新口径")
	contextCLI(t, root, "context", "record", "asset", "--url", "https://example.org/spec", "--rev", "rev 2")
	out := contextCLI(t, root, "context", "recall", "--repo", "web", "--kind", "doc", "--decisions", "all", "--history", "--json")
	for _, value := range []string{"原仓库切片", "rev 2", "AST-001", "可复核的新口径", "change_only", "antigravity"} {
		if !strings.Contains(out, value) {
			t.Errorf("legacy round trip lost %q: %s", value, out)
		}
	}
	state := decodeContextResult[contextState](t, string(readContextFixture(t, root, prefix+"state.json")))
	if state.ChangeBranch != "feature/context" || state.Requirements[0].Detail != "保留原文" || state.Repos["web"].DevTaskURL != "https://example.org/tasks/1" {
		t.Fatalf("legacy state lost fields: %+v", state)
	}
}

func TestChangeContextArchiveAndCredentialProtection(t *testing.T) {
	root := contextProjectFixture(t, "--with-context", "--skip-skills")
	contextCLI(t, root, "context", "init", "--title", "Release handoff")
	const credential = "ghp_" + "123456789ABCDEFGHIJKLMN"
	contextCLIFails(t, root, "refused suspected credentials", "context", "record", "note", "--summary", "normal", "--actor", credential)
	writeContextFixture(t, root, "topic.md", "password = \"longfictionalpassword\"\n")
	contextCLIFails(t, root, "refused suspected credentials", "context", "record", "topic", "--slug", "unsafe", "--title", "Test", "--body-file", "topic.md")
	writeContextFixture(t, root, "topic.md", "# Historic topic\nunique archive query needle\n")
	contextCLI(t, root, "context", "record", "topic", "--slug", "historical", "--title", "Topic", "--body-file", "topic.md")
	contextCLI(t, root, "context", "record", "decision", "--title", "Route API", "--decision", "Stable API routing",
		"--rationale", "Verified by the contract", "--durability", "long_term")
	writeContextFixture(t, root, ".aiw/context/repos/unsafe.md", "Bearer "+strings.Repeat("x", 24))
	checkOut := contextCLIFails(t, root, "suspected credential", "context", "check", "--json")
	if strings.Contains(checkOut, strings.Repeat("x", 24)) {
		t.Fatal("check exposed the credential")
	}
	id := "2026-11-context-test"
	contextCLIFails(t, root, "archive safety check", "context", "archive", "--id", id, "--force")
	if _, err := os.Stat(filepath.Join(root, ".aiw/archive", id+".zip")); !os.IsNotExist(err) {
		t.Fatalf("unsafe archive was published: %v", err)
	}
	if err := os.Remove(filepath.Join(root, ".aiw/context/repos/unsafe.md")); err != nil {
		t.Fatal(err)
	}
	contextCLIFails(t, root, "refused suspected credentials", "context", "archive", "--id", id, "--outcome", credential, "--force")
	contextCLIFails(t, root, "valid month", "context", "archive", "--id", "2026-99-context-test")
	frozen, err := freezeContextFiles(root, ".aiw/context")
	if err != nil {
		t.Fatal(err)
	}
	args := []string{"context", "archive", "--json", "--id", id, "--outcome", "Delivered web and API", "--promoted", "docs/protocol.md"}
	contextCLI(t, root, args...)
	if _, err := os.Stat(filepath.Join(root, ".aiw/context/state.json")); !os.IsNotExist(err) {
		t.Fatalf("active state remains after archive: %v", err)
	}
	archive := readContextFixture(t, root, filepath.Join(".aiw", "archive", id+".zip"))
	z, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, member := range z.File {
		names = append(names, member.Name)
		if member.Mode().Perm() != 0644 || member.Modified.Year() != 1980 {
			t.Fatalf("noncanonical ZIP metadata for %s: %s %s", member.Name, member.Mode(), member.Modified)
		}
	}
	if !slices.IsSorted(names) || !slices.Contains(names, "topics/historical.md") {
		t.Fatalf("noncanonical members: %v", names)
	}
	for _, command := range [][]string{
		{"--archives"},
		{"--archive", id},
		{"--archive", id, "--file", "topics/historical.md"},
		{"--query", "unique archive query", "--include-archive", "--include-docs=false"},
	} {
		if got := contextCLI(t, root, append([]string{"context", "recall", "--json"}, command...)...); !strings.Contains(got, id) {
			t.Errorf("missing archived context in %v: %s", command, got)
		}
	}
	summary := contextCLI(t, root, "context", "recall", "--archive", id)
	for _, content := range []string{"Delivered web and API", "docs/protocol.md", "Active decisions", "Stable API routing", "Archive-only"} {
		if !strings.Contains(summary, content) {
			t.Errorf("summary missing %q", content)
		}
	}
	for name, raw := range frozen {
		writeContextFixture(t, root, filepath.Join(".aiw", "context", name), string(raw))
	}
	contextCLIFails(t, root, "archive already exists", args...)
	if !bytes.Equal(archive, readContextFixture(t, root, filepath.Join(".aiw", "archive", id+".zip"))) ||
		!bytes.Equal(frozen["state.json"], readContextFixture(t, root, ".aiw/context/state.json")) {
		t.Fatal("repeated archive modified existing ZIP or active state")
	}
	raw := readContextFixture(t, root, "aiw.yaml")
	writeContextFixture(t, root, "aiw.yaml", strings.Replace(string(raw), "enabled: true", "enabled: true\n    archiveDir: .aiw/other-archive", 1))
	contextCLI(t, root, args...)
	if !bytes.Equal(archive, readContextFixture(t, root, filepath.Join(".aiw", "other-archive", id+".zip"))) {
		t.Fatal("same snapshot and metadata produced different ZIP bytes")
	}
}

func TestChangeContextRejectsSymlinksAndCorruptData(t *testing.T) {
	root := contextProjectFixture(t, "--with-context", "--skip-skills")
	contextCLI(t, root, "context", "init")
	writeContextFixture(t, root, "protected.md", "untouched")
	if err := os.Symlink(filepath.Join(root, "protected.md"), filepath.Join(root, ".aiw/context/topics/linked.md")); err != nil {
		t.Fatal(err)
	}
	contextCLIFails(t, root, "cannot safely read", "context", "record", "topic", "--slug", "linked", "--title", "Invalid")
	contextCLIFails(t, root, "archive safety check", "context", "archive", "--force")
	if string(readContextFixture(t, root, "protected.md")) != "untouched" {
		t.Fatal("symlink target changed")
	}
	if err := os.Remove(filepath.Join(root, ".aiw/context/topics/linked.md")); err != nil {
		t.Fatal(err)
	}
	writeContextFixture(t, root, ".aiw/context/assets.json", `{"version":1,"items":[{"id":"AST-001","kind":"doc","title":"a","url":"https://example.org"},{"id":"AST-001","kind":"doc","title":"b","url":"https://example.org"}]}`)
	contextCLIFails(t, root, "duplicate asset URL", "context", "check")
	writeContextFixture(t, root, ".aiw/context/assets.json", `{"version":1,"items":[]}`)
	writeContextFixture(t, root, ".aiw/context/timeline.jsonl", "{broken}\n")
	contextCLIFails(t, root, "invalid event", "context", "check")
	writeContextFixture(t, root, ".aiw/context/timeline.jsonl", "")
	writeContextFixture(t, root, ".aiw/context/topics/encoded.json", `{"password":"\u0061\u0062\u0063\u0064\u0065\u0066\u0067\u0068\u0069\u006a\u006b\u006c\u006d"}`)
	contextCLIFails(t, root, "suspected credential", "context", "check")
	contextCLIFails(t, root, "archive safety check", "context", "archive", "--force")
}

func TestChangeContextConcurrentRecords(t *testing.T) {
	root := contextProjectFixture(t, "--with-context", "--skip-skills")
	const count = 8
	errs := make(chan error, count)
	var writes sync.WaitGroup
	for i := range count {
		writes.Add(1)
		go func() {
			defer writes.Done()
			_, err := runChangeContextCLI(root, "context", "record", "note", "--summary", fmt.Sprintf("write %d", i))
			errs <- err
		}()
	}
	writes.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	report := decodeContextResult[struct {
		History []contextEvent `json:"history"`
	}](t, contextCLI(t, root, "context", "recall", "--history", "--json"))
	if len(report.History) != count {
		t.Fatalf("lost concurrent timeline events: %v", report.History)
	}
}

func TestChangeContextLiveAndCloseGate(t *testing.T) {
	f := newFixture(t)
	f.mustRun(testEnv().registerRepo(f.root, os.Getenv("AIW_HOME"), "web", f.source["web"]))
	f.checkout()
	f.spec("web", "api")
	contextCLI(t, f.change, "context", "enable", "--skip-skills")
	contextCLI(t, f.change, "context", "init", "--title", "live")
	f.spec("web")
	contextCLI(t, f.change, "change", "materialize")
	writeContextFixture(t, f.change, "repos/web/dirty.txt", "unsaved")
	out := contextCLI(t, f.change, "context", "brief", "--live", "--json")
	live := decodeContextResult[struct {
		Repositories []contextLiveRepo `json:"live_aiw_status"`
	}](t, out)
	if len(live.Repositories) != 1 || live.Repositories[0].Git == nil ||
		!live.Repositories[0].Git.Dirty || len(live.Repositories[0].Git.Head) != 40 ||
		live.Repositories[0].Git.Branch != "feat/integration" {
		t.Fatalf("live report mismatch: %s", out)
	}
	contextCLIFails(t, f.change, "--allow-unarchived", "change", "close", "--allow-unpushed", "--discard-changes")
	if _, err := os.Stat(filepath.Join(f.change, "repos/web/dirty.txt")); err != nil {
		t.Fatalf("close gate released worktrees: %v", err)
	}
	contextCLI(t, f.change, "change", "close", "--allow-unpushed", "--discard-changes", "--allow-unarchived")
	if _, err := os.Stat(filepath.Join(f.change, ".aiw/context/state.json")); err != nil {
		t.Fatalf("close removed active context in the control plane worktree: %v", err)
	}
}

func TestChangeContextSecretPatterns(t *testing.T) {
	for _, text := range []string{
		"eyJabcdefghijk.abcdefghijkl.abcdefghijkl",
		"Bearer Abcdef123456abcdef",
		"-----BEGIN OPENSSH PRIVATE KEY-----",
		"ghp_" + strings.Repeat("a", 22),
		"sk-proj-" + strings.Repeat("a", 22),
		"AKIA" + strings.Repeat("A", 16),
		"cookie: " + strings.Repeat("a", 15),
		"password=" + strings.Repeat("a", 15),
		"authorization: " + strings.Repeat("a", 15),
		"session_id=" + strings.Repeat("a", 15),
	} {
		if len(contextSecretKinds(text)) == 0 {
			t.Error("a synthetic credential pattern was not detected")
		}
	}
}

func TestChangeContextOptInInstallerOfflineFallback(t *testing.T) {
	root := contextProjectFixture(t, "--skip-skills")
	fakeBin := t.TempDir()
	for _, name := range []string{"node", "npx"} {
		if err := os.WriteFile(filepath.Join(fakeBin, name), []byte("#!/bin/sh\nexit 67\n"), 0755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", fakeBin)
	contextCLI(t, root, "context", "enable", "--json")
	contextCLI(t, root, "context", "enable", "--json")
	if !matchesBundledSkill(root, "aiw") {
		t.Fatal("offline opt-in did not install the complete bundled skill")
	}
}

func TestChangeContextBoundedBriefAndForcedArchive(t *testing.T) {
	root := contextProjectFixture(t, "--with-context", "--skip-skills")
	config := string(readContextFixture(t, root, "aiw.yaml"))
	writeContextFixture(t, root, "aiw.yaml", strings.Replace(config, "enabled: true", "enabled: true\n    indexMaxBytes: 1100\n    indexMaxTokens: 450", 1))
	goal := strings.Repeat("持续演进", 900)
	contextCLI(t, root, "context", "init", "--goal", goal, "--focus", goal)
	contextCLI(t, root, "context", "record", "requirement", "--title", goal)
	check := decodeContextResult[contextCheck](t, contextCLI(t, root, "context", "check", "--json"))
	if check.Metrics.IndexBytes > 1100 || check.Metrics.IndexTokens > 450 ||
		!bytes.Contains(readContextFixture(t, root, ".aiw/context/state.json"), []byte(goal)) {
		t.Fatalf("did not bound L0 while preserving full state: %+v", check.Metrics)
	}
	writeContextFixture(t, root, ".aiw/context/index.md", "stale brief\n")
	contextCLIFails(t, root, "non-security", "context", "archive")
	result := decodeContextResult[struct {
		ID string `json:"id"`
	}](t, contextCLI(t, root, "context", "archive", "--force", "--json"))
	if err := validateArchiveID(result.ID); err != nil {
		t.Fatal(err)
	}
	if out := contextCLI(t, root, "context", "recall", "--archive", result.ID); !strings.Contains(out, "Forced archive check") {
		t.Fatal("forced integrity failure missing in archive summary")
	}
}

func TestChangeContextDynamicCompletion(t *testing.T) {
	root := contextProjectFixture(t, "--with-context", "--skip-skills")
	contextCLI(t, root, "context", "record", "repo", "--name", "external-system", "--external")
	contextCLI(t, root, "context", "record", "topic", "--slug", "handoff", "--title", "Handoff")
	for _, tc := range []struct {
		flag, prefix, want string
	}{
		{"--repo", "external", "external-system"},
		{"--topic", "hand", "handoff"},
		{"--kind", "doc,pi", "doc,pipeline"},
	} {
		if out := contextCLI(t, root, "__complete", "context", "recall", tc.flag, tc.prefix); !strings.Contains(out, tc.want) {
			t.Errorf("completion %s missing %q: %s", tc.flag, tc.want, out)
		}
	}
}
