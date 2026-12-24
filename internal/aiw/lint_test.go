package aiw

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func lintFixture(t *testing.T) string {
	t.Helper()
	root := contextProjectFixture(t, "--with-context")
	git := exec.Command(os.Getenv("AIW_GIT"), "-C", root, "symbolic-ref", "HEAD", "refs/heads/main")
	if err := git.Run(); err != nil {
		t.Fatal(err)
	}
	writeContextFixture(t, root, "aiw.yaml", "version: 1\nname: test\nbase: main\ncontext:\n  enabled: true\nrepos:\n  api:\n    remote: https://example.invalid/api.git\n    base: main\n    metadata:\n      psm: team.api\n      runtime: go\n")
	writeContextFixture(t, root, ".aiw/aiw-toolchain.env", "AIW_VERSION=v1.0.0\n")
	writeContextFixture(t, root, ".openviking/config.json", `{"token_budget":"1000","api_key_env":"DEMO_API_KEY"}`)
	writeContextFixture(t, root, ".openviking/source-baseline.json", "{}\n")
	writeContextFixture(t, root, ".aiw/change.yaml", "version: 1\nrepos: []\n")
	writeContextFixture(t, root, ".agents/mcp.json", `{"mcpServers":{"demo":{"env":{"API_KEY":"${API_KEY}"}}}}`)
	writeContextFixture(t, root, "scripts/teardown.sh", "test -f x || { echo 'missing x' >&2; exit 1; }\n")
	if err := syncAgentInstructions(root); err != nil {
		t.Fatal(err)
	}
	return root
}

func lintResult(t *testing.T, root string, wantCode int, args ...string) lintReport {
	t.Helper()
	out, err := runChangeContextCLI(root, append([]string{"lint", "--json"}, args...)...)
	code, report := ExitStatus(err)
	if code != wantCode || report {
		t.Fatalf("expected exit %d, got %d (report %t): %v\n%s", wantCode, code, report, err, out)
	}
	return decodeContextResult[lintReport](t, out)
}

func TestLintCleanAndReadOnly(t *testing.T) {
	root := lintFixture(t)
	before := readContextFixture(t, root, "AGENTS.md")
	result := lintResult(t, root, 0)
	if len(result.Findings) != 0 || result.AgentsTokens <= 0 {
		t.Fatalf("unexpected findings: %+v", result)
	}
	if !bytes.Equal(before, readContextFixture(t, root, "AGENTS.md")) {
		t.Fatal("read-only lint wrote AGENTS")
	}
}

func TestLintP0AndRedaction(t *testing.T) {
	root := lintFixture(t)
	secret := "ghp_" + strings.Repeat("a", 25)
	writeContextFixture(t, root, ".aiw/context/private.json", `{"value":"`+secret+`"}`)
	writeContextFixture(t, root, ".env", "API_KEY=synthetic-short\n")
	writeContextFixture(t, root, "config.json", `{"token":"synthetic-json"}`)
	writeContextFixture(t, root, ".aiw/change.yaml", "version: 1\nrepos: [api]\n")
	writeContextFixture(t, root, ".agents/mcp.json", `{"mcpServers":{"dead":{"env":{"ACCESS_TOKEN":""}}}}`)
	writeContextFixture(t, root, ".agents/skills/aiw/sub/SKILL.md", "nested\n")
	writeContextFixture(t, root, "AGENTS.md", "# Team\n"+agentStart+"\nold\n"+agentEnd+"\n"+strings.Repeat("word ", 2100))
	out, err := runChangeContextCLI(root, "lint", "--json", "--fix")
	code, report := ExitStatus(err)
	if code != 1 || report || strings.Contains(out, secret) || strings.Contains(out, "synthetic-short") || strings.Contains(out, "synthetic-json") {
		t.Fatal("P0 lint failed to block or redact")
	}
	result := decodeContextResult[lintReport](t, out)
	want := map[string]int{"credential": 3, "main-change-selection": 1, "agents-drift": 1, "agents-budget": 1, "nested-skill": 1, "mcp-empty-credential": 1}
	for _, finding := range result.Findings {
		if finding.Severity == "P0" {
			want[finding.ID]--
		}
	}
	for id, count := range want {
		if count != 0 {
			t.Errorf("%s missing or unexpected duplicate (%d)", id, count)
		}
	}
	if len(result.Fixed) != 0 || !bytes.Contains(readContextFixture(t, root, "AGENTS.md"), []byte("old")) {
		t.Fatal("blocked fix changed file")
	}
}

func TestLintEnvironmentReferencesAllowFix(t *testing.T) {
	root := lintFixture(t)
	writeContextFixture(t, root, "scripts/setup.sh", "export ACCESS_TOKEN=\"$ACCESS_TOKEN\"\nexport PASSWORD=\"${SERVICE_PASSWORD}\"\n")
	writeContextFixture(t, root, "config.json", `{"access_token":"$SERVICE_ACCESS_TOKEN","password":"${SERVICE_PASSWORD}"}`)
	writeContextFixture(t, root, "AGENTS.md", agentStart+"\nold\n"+agentEnd+"\n")
	result := lintResult(t, root, 0, "--fix")
	if len(result.Fixed) != 1 || len(result.Findings) != 0 {
		t.Fatalf("references blocked managed repair: %+v", result)
	}
	// A reference must not hide a separate generic assignment or recognizable signature.
	for _, synthetic := range []string{"password=" + strings.Repeat("a", 15), "ghp_" + strings.Repeat("a", 25)} {
		writeContextFixture(t, root, "scripts/setup.sh", "export ACCESS_TOKEN=\"$ACCESS_TOKEN\"\n"+synthetic+"\n")
		writeContextFixture(t, root, "AGENTS.md", agentStart+"\nold\n"+agentEnd+"\n")
		result = lintResult(t, root, 1, "--fix")
		if len(result.Fixed) != 0 || !bytes.Contains(readContextFixture(t, root, "AGENTS.md"), []byte("old")) {
			t.Fatal("literal credential did not block repair")
		}
		found := false
		for _, finding := range result.Findings {
			if finding.ID == "credential" && finding.Severity == "P0" {
				found = true
			}
		}
		if !found {
			t.Fatal("literal credential was not detected")
		}
	}
}

func TestLintP1(t *testing.T) {
	root := lintFixture(t)
	writeContextFixture(t, root, "aiw.yaml", "version: 1\nname: test\nbase: main\nrepos:\n  api:\n    remote: https://example.invalid/api.git\n    base: main\n")
	// Turn off context and synchronize the expected block to isolate P1.
	if err := syncAgentInstructions(root); err != nil {
		t.Fatal(err)
	}
	writeContextFixture(t, root, ".aiw/aiw-toolchain.env", "AIW_VERSION=v0.3.0\n")
	writeContextFixture(t, root, "HANDOFF.md", "# Handoff\n")
	writeContextFixture(t, root, ".aiw/context/index.md", "active\n")
	for _, file := range []string{"config.json", "source-baseline.json"} {
		if err := os.Remove(filepath.Join(root, ".openviking", file)); err != nil {
			t.Fatal(err)
		}
	}
	writeContextFixture(t, root, "scripts/teardown.sh", "test -f x\n")
	writeContextFixture(t, root, ".agents/skills/large/SKILL.md", strings.Repeat("long line\n", 41))
	writeContextFixture(t, root, ".agents/skills/large-token/SKILL.md", strings.Repeat("word ", 1100))
	result := lintResult(t, root, 0)
	want := map[string]int{"aiw-version": 1, "context-disabled": 1, "duplicate-handoff": 1, "metadata-psm": 1, "metadata-runtime": 1, "openviking-missing": 2, "silent-teardown-test": 1, "skill-budget": 2}
	for _, finding := range result.Findings {
		if finding.Severity == "P1" {
			want[finding.ID]--
		}
	}
	for id, count := range want {
		if count != 0 {
			t.Errorf("%s missing or unexpected duplicate (%d): %+v", id, count, result)
		}
	}
}

func TestLintFixPreservesTeamBytesAndIsIdempotent(t *testing.T) {
	root := lintFixture(t)
	prefix, suffix := "# Team\r\n\r\n", "\r\n# More\r\n"
	old := prefix + agentStart + "\r\nold\r\n" + agentEnd + suffix
	writeContextFixture(t, root, "AGENTS.md", old)
	lintResult(t, root, 1)
	if string(readContextFixture(t, root, "AGENTS.md")) != old {
		t.Fatal("default lint changed file")
	}
	result := lintResult(t, root, 0, "--fix")
	newText := readContextFixture(t, root, "AGENTS.md")
	if len(result.Fixed) != 1 || !bytes.HasPrefix(newText, []byte(prefix)) || !bytes.HasSuffix(newText, []byte(suffix)) {
		t.Fatal("fix lost team bytes")
	}
	result = lintResult(t, root, 0, "--fix")
	if len(result.Fixed) != 0 || !bytes.Equal(newText, readContextFixture(t, root, "AGENTS.md")) {
		t.Fatal("fix not idempotent")
	}
	invalid := agentStart + "\n"
	writeContextFixture(t, root, "AGENTS.md", invalid)
	lintResult(t, root, 1, "--fix")
	if string(readContextFixture(t, root, "AGENTS.md")) != invalid {
		t.Fatal("malformed block was modified")
	}
}

func TestLintSymlinkAndChangeBranch(t *testing.T) {
	root := lintFixture(t)
	git := exec.Command(os.Getenv("AIW_GIT"), "-C", root, "symbolic-ref", "HEAD", "refs/heads/change/example")
	if err := git.Run(); err != nil {
		t.Fatal(err)
	}
	writeContextFixture(t, root, ".aiw/change.yaml", "version: 1\nrepos: [api]\n")
	lintResult(t, root, 0)
	outside := filepath.Join(t.TempDir(), "rules")
	if err := os.WriteFile(outside, []byte("outside"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, "AGENTS.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "AGENTS.md")); err != nil {
		t.Fatal(err)
	}
	lintResult(t, root, 2, "--fix")
	got, err := os.ReadFile(outside)
	if err != nil || string(got) != "outside" {
		t.Fatal("symlink target modified")
	}
}

func TestLintFixDoesNotRewriteGlobalManagedSection(t *testing.T) {
	root := lintFixture(t)
	old := agentStart + "\n<managed-section-start:global>\nexternal rule\n</managed-section-end:global>\n" + agentEnd + "\n"
	writeContextFixture(t, root, "AGENTS.md", old)
	result := lintResult(t, root, 1, "--fix")
	if len(result.Fixed) != 0 || string(readContextFixture(t, root, "AGENTS.md")) != old {
		t.Fatal("lint overwrote a separately managed global section")
	}
	lintResult(t, root, 2, "--agents-max-tokens", "0")
}

func TestLintNpmLockAndLegacySkillFiles(t *testing.T) {
	root := lintFixture(t)
	if err := os.Remove(filepath.Join(root, ".aiw/aiw-toolchain.env")); err != nil {
		t.Fatal(err)
	}
	writeContextFixture(t, root, "package.json", `{"devDependencies":{"@chlrc/aiw":"1.0.0"}}`)
	lintResult(t, root, 0)
	writeContextFixture(t, root, "package.json", `{"devDependencies":{"@chlrc/aiw":"^1.0.0"}}`)
	writeContextFixture(t, root, "package-lock.json", `{"packages":{"node_modules/@chlrc/aiw":{"version":"0.3.0"}}}`)
	result := lintResult(t, root, 0)
	if len(result.Findings) != 2 || result.Findings[0].ID != "aiw-version" || result.Findings[1].ID != "aiw-version" {
		t.Fatal("non-exact lock was not identified")
	}
	for _, legacy := range []string{"aiw-init", "aiw-reference", "aiw-context"} {
		writeContextFixture(t, root, ".agents/skills/"+legacy+"/SKILL.md", "legacy user content")
	}
	contextCLI(t, root, "context", "enable")
	for _, legacy := range []string{"aiw-init", "aiw-reference", "aiw-context"} {
		if string(readContextFixture(t, root, ".agents/skills/"+legacy+"/SKILL.md")) != "legacy user content" {
			t.Fatalf("legacy skill %s was modified", legacy)
		}
	}
}
