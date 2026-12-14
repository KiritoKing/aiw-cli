package aiw

import (
	"io/fs"
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestContextHandoffOptInAndEmpty(t *testing.T) {
	root := contextProjectFixture(t, "--skip-skills")
	if out := contextCLIFails(t, root, "aiw context enable", "context", "handoff"); out != "" {
		t.Fatal("disabled handoff emitted a summary")
	}
	contextCLI(t, root, "context", "enable", "--skip-skills")
	if out := contextCLIFails(t, root, "aiw context init", "context", "handoff", "--json"); out != "" {
		t.Fatal("uninitialized handoff emitted a summary")
	}
	contextCLI(t, root, "context", "init", "--title", "Empty handoff")
	result := decodeContextResult[map[string]any](t, contextCLI(t, root, "context", "handoff", "--json"))
	for _, key := range []string{"requirements", "repos", "decisions", "open_items", "evidence"} {
		items, ok := result[key].([]any)
		if !ok || len(items) != 0 {
			t.Errorf("%s should be an empty JSON array, got %v", key, result[key])
		}
	}
	if _, ok := result["live"]; ok {
		t.Error("live status appeared without --live")
	}
}

func TestContextHandoffProjection(t *testing.T) {
	root := contextProjectFixture(t, "--with-context", "--skip-skills")
	const title = "Handoff [overview](#target)\n## Forged heading"
	const next = "Review the summary"
	contextCLI(t, root, "context", "init", "--title", title, "--goal", "Align the entry points", "--stage", "integration", "--focus", "Contract review")
	for _, args := range [][]string{
		{"requirement", "--id", "REQ-001", "--title", "Verify contract", "--detail", "Compare request shapes", "--status", "done", "--scope", "web"},
		{"repo", "--name", "web", "--status", "ready", "--summary", "Web checklist complete", "--mr-url", "https://example.org/handoff-hidden/web", "--append-note", "Omitted repository note"},
		{"repo", "--name", "api", "--status", "active", "--summary", "API test run queued"},
		{"decision", "--id", "DEC-001", "--title", "Superseded routing", "--decision", "Call web"},
		{"decision", "--id", "DEC-002", "--title", "Shared routing", "--decision", "Call the API", "--supersedes", "DEC-001", "--source-url", "https://example.org/handoff-hidden/decision"},
		{"open-item", "--id", "BLK-001", "--title", "Confirm staging", "--detail", "Waiting for availability", "--status", "blocked"},
		{"open-item", "--id", "BLK-002", "--title", "Follow up on coverage"},
		{"open-item", "--id", "BLK-003", "--title", "Resolved setup", "--status", "resolved"},
		{"asset", "--id", "AST-001", "--kind", "report", "--title", "Contract report", "--summary", "One case missing", "--status", "incomplete", "--url", "https://example.org/handoff-hidden/report"},
		{"asset", "--id", "AST-002", "--kind", "pipeline", "--title", "Integration pipeline", "--summary", "Awaiting a runner", "--status", "queued"},
		{"asset", "--id", "AST-003", "--kind", "mr", "--title", "API change review", "--summary", "Draft published", "--status", "draft"},
		{"asset", "--id", "AST-004", "--kind", "doc", "--title", "Omitted documentation"},
		{"topic", "--slug", "setup", "--title", "Setup notes", "--body", "Omitted topic body"},
	} {
		contextCLI(t, root, append([]string{"context", "record", "--actor", "Omitted author", "--harness", "Omitted harness"}, args...)...)
	}
	const statePath = ".aiw/context/state.json"
	state := decodeContextResult[map[string]any](t, string(readContextFixture(t, root, statePath)))
	updatedAt, ok := state["updated_at"].(string)
	if !ok || updatedAt == "" {
		t.Fatal("fixture has no recorded update time")
	}
	writeContextFixture(t, root, ".aiw/context/index.md", "# Stale derived index\n")
	before := snapshotHandoffWorktree(t, root)
	jsonOut, diag, err := runCLI(root, "--verbose", "context", "handoff", "--next", next, "--json")
	if err != nil || strings.Contains(diag, `git ["status"`) {
		t.Fatalf("offline handoff failed or probed Git status: %v\n%s", err, diag)
	}
	markdown := contextCLI(t, root, "context", "handoff", "--next", next)
	result := decodeContextResult[map[string]any](t, jsonOut)
	metadata := map[string]any{
		"title": title, "goal": "Align the entry points", "stage": "integration", "focus": "Contract review",
		"updated_at": updatedAt, "next": next,
	}
	for key, want := range metadata {
		if result[key] != want {
			t.Errorf("%s = %q, want %q", key, result[key], want)
		}
	}
	for key, want := range map[string][]map[string]any{
		"repos": {
			{"name": "api", "status": "active", "summary": "API test run queued"},
			{"name": "web", "status": "ready", "summary": "Web checklist complete"},
		},
		"decisions": {{"id": "DEC-002", "title": "Shared routing", "decision": "Call the API"}},
		"evidence": {
			{"id": "AST-001", "kind": "report", "title": "Contract report", "status": "incomplete", "summary": "One case missing"},
			{"id": "AST-002", "kind": "pipeline", "title": "Integration pipeline", "status": "queued", "summary": "Awaiting a runner"},
			{"id": "AST-003", "kind": "mr", "title": "API change review", "status": "draft", "summary": "Draft published"},
		},
	} {
		got := decodeHandoffRows(t, result, key)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s = %v, want %v", key, got, want)
		}
	}
	for key, want := range map[string][]map[string]any{
		"requirements": {{"id": "REQ-001", "title": "Verify contract", "detail": "Compare request shapes", "status": "done"}},
		"open_items": {
			{"id": "BLK-001", "title": "Confirm staging", "detail": "Waiting for availability", "status": "blocked"},
			{"id": "BLK-002", "title": "Follow up on coverage", "status": "open"},
		},
	} {
		got := decodeHandoffRows(t, result, key)
		if len(got) != len(want) {
			t.Errorf("%s = %v, want %v", key, got, want)
			continue
		}
		for i, fields := range want {
			for field, value := range fields {
				if got[i][field] != value {
					t.Errorf("%s[%d].%s = %q, want %q", key, i, field, got[i][field], value)
				}
			}
		}
	}
	markdownText := strings.ReplaceAll(markdown, "\\", "")
	for _, value := range []string{
		"overview", "Forged heading", "Align the entry points", "integration", "Contract review", updatedAt, next,
		"REQ-001", "Verify contract", "Compare request shapes", "API test run queued", "Web checklist complete",
		"DEC-002", "Shared routing", "Call the API", "Confirm staging", "Waiting for availability", "Follow up on coverage",
		"AST-001", "Contract report", "One case missing", "AST-002", "Integration pipeline", "Awaiting a runner", "AST-003", "API change review", "Draft published",
	} {
		if !strings.Contains(markdownText, value) {
			t.Errorf("Markdown handoff missing %q", value)
		}
	}
	if strings.Index(markdown, "API test run queued") > strings.Index(markdown, "Web checklist complete") {
		t.Error("Markdown repo summaries are not in name order")
	}
	if strings.Contains(markdown, "[overview](#target)") || strings.Contains(markdown, "\n## Forged heading") {
		t.Error("Markdown handoff rendered markup from the title")
	}
	for _, value := range []string{
		"Superseded routing", "Resolved setup", "Omitted", "example.org/handoff-hidden", "Stale derived index", root,
	} {
		if strings.Contains(jsonOut, value) || strings.Contains(markdown, value) {
			t.Errorf("handoff exposed excluded value %q", value)
		}
	}
	withoutNext := contextCLI(t, root, "context", "handoff", "--json")
	if strings.Contains(withoutNext, next) || !reflect.DeepEqual(before, snapshotHandoffWorktree(t, root)) {
		t.Fatal("handoff modified working tree files or persisted --next")
	}
}

func TestContextHandoffRejectsUnsafeOrCorruptData(t *testing.T) {
	root := contextProjectFixture(t, "--with-context", "--skip-skills")
	contextCLI(t, root, "context", "init", "--title", "Handoff fixture")
	const credential = "ghp_" + "123456789ABCDEFGHIJKLMN"
	assertRefused := func(args ...string) {
		t.Helper()
		out, stderr, err := runCLI(root, append([]string{"context", "handoff"}, args...)...)
		if out != "" || err == nil || !strings.Contains(err.Error(), "suspected credential") || strings.Contains(err.Error()+stderr, credential) {
			t.Fatal("handoff must refuse suspected credentials without emitting a summary or exposing the match")
		}
	}
	assertRefused("--next", credential)
	assertRefused("--next", credential, "--json")
	path := ".aiw/context/state.json"
	original := string(readContextFixture(t, root, path))
	writeContextFixture(t, root, path, strings.Replace(original, "Handoff fixture", credential, 1))
	assertRefused()
	assertRefused("--json")
	writeContextFixture(t, root, path, original)
	writeContextFixture(t, root, ".aiw/context/assets.json", `{"version":1,"items":[
		{"id":"AST-001","kind":"report","title":"First"},
		{"id":"AST-001","kind":"report","title":"Duplicate"}]}`)
	if out := contextCLIFails(t, root, "duplicate asset ID", "context", "handoff", "--json"); out != "" {
		t.Fatal("invalid v1 data emitted a summary")
	}
}

func TestContextHandoffLive(t *testing.T) {
	f := newFixture(t)
	for _, name := range []string{"web", "api"} {
		contextCLI(t, f.root, "repo", "register", name, "--source", f.source[name])
	}
	f.checkout()
	f.spec("web", "api")
	contextCLI(t, f.change, "context", "enable", "--skip-skills")
	contextCLI(t, f.change, "context", "init", "--title", "Live handoff")
	assertStatus := func(ready, rootDirty bool, count, businessReady, dirty int) {
		t.Helper()
		raw := contextCLI(t, f.change, "context", "handoff", "--live", "--json")
		result := decodeContextResult[map[string]any](t, raw)
		want := map[string]any{
			"ready": ready, "root_dirty": rootDirty, "business_count": float64(count),
			"business_ready": float64(businessReady), "business_dirty": float64(dirty),
		}
		if !reflect.DeepEqual(result["live"], want) {
			t.Errorf("live = %v, want %v", result["live"], want)
		}
	}
	assertStatus(false, true, 0, 0, 0)
	contextCLI(t, f.change, "change", "materialize")
	f.mustGit(f.change, "add", "--", "aiw.yaml", "AGENTS.md", ".aiw")
	f.mustGit(f.change, "commit", "-m", "record change context")
	assertStatus(true, false, 2, 2, 0)
	writeContextFixture(t, f.change, "repos/web/dirty.txt", "unsaved business change")
	writeContextFixture(t, f.change, "dirty.txt", "unsaved root change")
	assertStatus(true, true, 2, 2, 1)
	if markdown := contextCLI(t, f.change, "context", "handoff", "--live"); !strings.Contains(markdown, "2 ready, 1 dirty") {
		t.Error("Markdown handoff omitted live business status")
	}
	f.mustGit(f.change, "checkout", "-b", "feat/different-branch")
	if out := contextCLIFails(t, f.change, "branch", "context", "handoff", "--live", "--json"); out != "" {
		t.Fatal("live handoff emitted a partial summary when the branch mismatched")
	}
	contextCLI(t, f.change, "context", "handoff", "--json")
}

func decodeHandoffRows(t *testing.T, result map[string]any, key string) []map[string]any {
	t.Helper()
	rows, ok := result[key].([]any)
	if !ok {
		t.Fatalf("%s missing or not an array: %v", key, result[key])
	}
	items := make([]map[string]any, len(rows))
	for i, row := range rows {
		item, ok := row.(map[string]any)
		if !ok {
			t.Fatalf("%s[%d] is not a JSON object: %v", key, i, row)
		}
		items[i] = item
	}
	return items
}

func snapshotHandoffWorktree(t *testing.T, root string) map[string]string {
	t.Helper()
	files := make(map[string]string)
	worktree := os.DirFS(root)
	err := fs.WalkDir(worktree, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == ".git" {
			return fs.SkipDir
		}
		if entry.IsDir() {
			files[path+"/"] = ""
			return nil
		}
		data, err := fs.ReadFile(worktree, path)
		files[path] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}
