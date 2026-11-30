package aiw

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"
)

const defaultRuleProfiles = "profiles:\n  default: {sections: ['*']}\n  narrow: {sections: [beta]}\n"

func writeRuleFixtureFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0644); err != nil {
		t.Fatal(err)
	}
}

func readRuleFixtureFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func ruleFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	sections := filepath.Join(root, "rules", "sections")
	if err := os.MkdirAll(sections, 0755); err != nil {
		t.Fatal(err)
	}
	writeRuleFixtureFile(t, filepath.Join(root, "rules", "config.yaml"), "version: 1\n"+defaultRuleProfiles)
	for _, id := range []string{"zeta", "beta", "alpha"} {
		writeRuleFixtureFile(t, filepath.Join(sections, id+".md"), "## "+id+"\r\n\r\nThis is "+id+".\u2003\r\n")
	}
	return root
}

func ruleCLI(t *testing.T, root string, wantCode int, args ...string) rulesResult {
	t.Helper()
	args = append([]string{"rules"}, args...)
	out, stderr, err := runCLI(root, append(args, "--json")...)
	code, report := ExitStatus(err)
	if code != wantCode || report != (wantCode == 2) || stderr != "" {
		t.Fatalf("%v: exit=%d report=%t stdout=%q stderr=%q err=%v", args, code, report, out, stderr, err)
	}
	var result rulesResult
	if wantCode == 2 {
		if out != "" {
			t.Fatalf("%v: error emitted stdout: %q", args, out)
		}
		return result
	}
	if err := json.Unmarshal([]byte(out), &result); err != nil {
		t.Fatalf("%v: decoding %q: %v", args, out, err)
	}
	return result
}

func TestRulesCheckFixAndUnchangedMtime(t *testing.T) {
	root := ruleFixture(t)
	t.Setenv("AIW_HOME", filepath.Join(root, "unused-home"))
	t.Setenv("AIW_GIT", filepath.Join(root, "missing-git"))
	t.Setenv("PATH", root)
	path := filepath.Join(root, "AGENTS.md")
	initial := ruleCLI(t, root, 1, "check")
	if initial.Status != "drift" || !initial.Drift || initial.Updated || initial.Output != path ||
		initial.Profile != "default" || initial.Placement != "tail" || initial.Tokenizer != "o200k_base" || initial.MaxTokens != 2000 ||
		!reflect.DeepEqual(initial.Sections, []string{"alpha", "beta", "zeta"}) {
		t.Fatalf("missing snapshot: %+v", initial)
	}
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("check created the missing snapshot: %v", err)
	}
	if result := ruleCLI(t, root, 0, "check", "--fix"); result.Status != "ok" || !result.Drift || !result.Updated {
		t.Fatalf("check --fix on missing file: %+v", result)
	}
	original := readRuleFixtureFile(t, path)
	if strings.ContainsAny(original, "\r\u2003") {
		t.Fatalf("section text was not normalized: %q", original)
	}
	tampered := "\uFEFFPrefix\r\n" + strings.Replace(original, "This is beta.", "DRIFT", 1) + "\r\nSuffix"
	writeRuleFixtureFile(t, path, tampered)
	if drift := ruleCLI(t, root, 1, "check"); !drift.Drift || drift.Updated || readRuleFixtureFile(t, path) != tampered {
		t.Fatalf("check modified existing content: %+v", drift)
	}
	ruleCLI(t, root, 0, "check", "--fix")
	if text := readRuleFixtureFile(t, path); text != "\uFEFFPrefix\r\n"+original+"\r\nSuffix" {
		t.Fatalf("fix altered external bytes: %q", text)
	}
	stamp := time.Unix(1234567890, 0)
	if err := os.Chtimes(path, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	if result := ruleCLI(t, root, 0, "generate"); result.Drift || result.Updated {
		t.Fatalf("generate was not idempotent: %+v", result)
	}
	info, err := os.Stat(path)
	if err != nil || !info.ModTime().Equal(stamp) {
		t.Fatalf("unchanged snapshot mtime: %v, %v", info, err)
	}
	if _, err := os.Stat(os.Getenv("AIW_HOME")); !os.IsNotExist(err) {
		t.Fatalf("rules touched AIW_HOME: %v", err)
	}
}

func TestRulesSnapshotPlacementAndSlotReuse(t *testing.T) {
	block := func(id string) string { return ruleStart + id + ">\nBody of " + id + "\n" + ruleEnd + id + ">" }
	alpha, beta, zeta := block("alpha"), block("beta"), block("zeta")
	prefix, gap, suffix := "\uFEFFPrefix\r\n", "\r\n\tCustom gap\r\n", "\r\nSuffix"
	for _, tc := range []struct {
		name, placement, input, want string
		blocks                       []string
	}{
		{"first head", "head", prefix, "\uFEFF" + beta + "\n\n" + strings.TrimPrefix(prefix, "\uFEFF"), []string{beta}},
		{"first tail", "tail", prefix, prefix + "\n" + beta + "\n", []string{beta}},
		{"head growth", "head", prefix + beta + suffix, "\uFEFF" + zeta + "\n\n" + beta + "\n\n" + strings.TrimPrefix(prefix, "\uFEFF") + alpha + suffix, []string{zeta, beta, alpha}},
		{"tail growth", "tail", prefix + beta + suffix, prefix + zeta + suffix + "\n\n" + beta + "\n\n" + alpha + "\n", []string{zeta, beta, alpha}},
		{"reorder", "head", prefix + alpha + gap + zeta + suffix, prefix + zeta + gap + alpha + suffix, []string{zeta, alpha}},
		{"shrink", "tail", prefix + alpha + gap + zeta + suffix, prefix + beta + gap + suffix, []string{beta}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := composeRulesSnapshot(tc.input, tc.blocks, tc.placement)
			if err != nil || got != tc.want {
				t.Fatalf("got %q, %v, want %q", got, err, tc.want)
			}
			again, err := composeRulesSnapshot(got, tc.blocks, tc.placement)
			if err != nil || again != got {
				t.Fatalf("not idempotent: %q, %v", again, err)
			}
		})
	}
}

func TestRulesProfileSelection(t *testing.T) {
	root := ruleFixture(t)
	config := filepath.Join(root, "rules", "config.yaml")
	writeRuleFixtureFile(t, config, "version: 1\ndefaults: {profile: ordered, placement: head, tokenizer: cl100k_base, max_tokens: 1000}\nprofiles:\n  default: {}\n  ordered: {sections: [zeta, alpha, beta]}\n  narrow: {sections: [beta]}\n")
	result := ruleCLI(t, root, 0, "generate", "--source", "rules", "--sections", "alpha, zeta", "-o", "custom/agent.md")
	if result.Profile != "ordered" || result.Placement != "head" || result.Tokenizer != "cl100k_base" || result.MaxTokens != 1000 ||
		!reflect.DeepEqual(result.Sections, []string{"zeta", "alpha"}) || result.Output != filepath.Join(root, "custom", "agent.md") {
		t.Fatalf("explicit order/defaults: %+v", result)
	}
	result = ruleCLI(t, root, 0, "generate", "--profile", "default", "--sections", "*")
	if !reflect.DeepEqual(result.Sections, []string{"alpha", "beta", "zeta"}) {
		t.Fatalf("dictionary order: %+v", result)
	}
	for _, args := range [][]string{
		{"--sections", ""}, {"--sections", "alpha,,beta"}, {"--sections", "alpha,alpha"},
		{"--sections", "*,alpha"}, {"--sections", "missing"}, {"--profile", "unknown"},
		{"--profile", ""}, {"--profile", "narrow", "--sections", "alpha"},
		{"--placement", "middle"}, {"--tokenizer", "unsupported"},
	} {
		ruleCLI(t, root, 2, append([]string{"generate"}, args...)...)
	}
}

func TestRulesInvalidConfigs(t *testing.T) {
	for _, tc := range []struct{ name, config, message string }{
		{"duplicate root", "version: 1\nversion: 1\n" + defaultRuleProfiles, "duplicate YAML key"},
		{"duplicate default", "version: 1\ndefaults: {profile: default, profile: narrow}\n" + defaultRuleProfiles, "duplicate YAML key"},
		{"duplicate profile", "version: 1\nprofiles:\n  default: {}\n  default: {}\n", "duplicate YAML key"},
		{"duplicate profile field", "version: 1\nprofiles:\n  default: {sections: [alpha], sections: [beta]}\n", "duplicate YAML key"},
		{"multiple documents", "version: 1\n" + defaultRuleProfiles + "---\n{}", "single YAML document"},
		{"unknown top field", "version: 1\ntypo: true\n" + defaultRuleProfiles, "unknown config field"},
		{"unknown default field", "version: 1\ndefaults: {typo: true}\n" + defaultRuleProfiles, "unknown defaults field"},
		{"unknown profile field", "version: 1\nprofiles:\n  default: {}\n  narrow: {typo: true}\n", "unknown profile narrow field"},
		{"invalid version", "version: '1'\n" + defaultRuleProfiles, "version must be 1"},
		{"missing profiles", "version: 1\n", "profiles must be a mapping"},
		{"invalid profile body", "version: 1\nprofiles: {default: []}\n", "must be a mapping"},
		{"empty profile selection", "version: 1\nprofiles: {default: {sections: []}}\n", "nonempty array"},
		{"null profile selection", "version: 1\nprofiles: {default: {sections: null}}\n", "nonempty array"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := parseRulesConfig(tc.config); err == nil || !strings.Contains(err.Error(), tc.message) {
				t.Fatalf("config %q: expected %q, got %v", tc.config, tc.message, err)
			}
		})
	}
	root := ruleFixture(t)
	for _, selection := range []string{"['*', alpha]", "[alpha, alpha]", "[absent]"} {
		writeRuleFixtureFile(t, filepath.Join(root, "rules", "config.yaml"), "version: 1\nprofiles: {default: {sections: "+selection+"}}\n")
		ruleCLI(t, root, 2, "generate")
	}
}

func TestRulesInvalidInputNeverOverwrites(t *testing.T) {
	for _, tc := range []struct{ name, filename, input string }{
		{"unclosed", "AGENTS.md", "<managed-section-start:alpha>unfinished"},
		{"orphan end", "AGENTS.md", "</managed-section-end:alpha>"},
		{"mismatch", "AGENTS.md", "<managed-section-start:alpha>x</managed-section-end:beta>"},
		{"nested", "AGENTS.md", "<managed-section-start:alpha><managed-section-start:beta></managed-section-end:beta></managed-section-end:alpha>"},
		{"duplicate", "AGENTS.md", strings.Repeat("<managed-section-start:alpha>x</managed-section-end:alpha>", 2)},
		{"malformed", "AGENTS.md", "<managed-section-start:alpha"},
		{"invalid title", "AGENTS.md", "<managed-section-start:Bad Title>x</managed-section-end:Bad Title>"},
		{"empty title", "AGENTS.md", "<managed-section-start:>"},
		{"invalid UTF-8 snapshot", "AGENTS.md", "\xff\xfe\x80"},
		{"invalid UTF-8 configuration", "rules/config.yaml", "\xff\xfe\x80"},
		{"invalid UTF-8 section", "rules/sections/alpha.md", "rules\xff"},
		{"invalid filename", "rules/sections/A.md", "rules"},
		{"empty module", "rules/sections/alpha.md", "\n\u2003\t"},
		{"reserved marker in module", "rules/sections/alpha.md", "text </managed-section-end:broken"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := ruleFixture(t)
			out := filepath.Join(root, "AGENTS.md")
			writeRuleFixtureFile(t, out, "custom\r\n")
			input := filepath.Join(root, tc.filename)
			writeRuleFixtureFile(t, input, tc.input)
			before := readRuleFixtureFile(t, out)
			ruleCLI(t, root, 2, "check", "--fix")
			if readRuleFixtureFile(t, out) != before || readRuleFixtureFile(t, input) != tc.input {
				t.Fatal("invalid input changed a source or the snapshot")
			}
		})
	}
}

func TestRulesOfflineBudget(t *testing.T) {
	for _, tc := range []struct {
		text string
		o, c int
	}{
		{"hello world", 2, 2},
		{"AIW 分板块 AGENTS.md\r\n👩‍💻 1234 café", 18, 21},
		{"\uFEFF\uFEFF\uFEFF", 2, 3},
	} {
		for encoding, want := range map[string]int{"o200k_base": tc.o, "cl100k_base": tc.c} {
			got, err := countRulesTokens(tc.text, encoding)
			if err != nil || got != want {
				t.Fatalf("%s %q: got %d, %v, want %d", encoding, tc.text, got, err, want)
			}
		}
	}
	if _, err := countRulesTokens("text <|endoftext|>", "o200k_base"); err == nil {
		t.Fatal("accepted reserved encoding token")
	}
	root := ruleFixture(t)
	output := filepath.Join(root, "AGENTS.md")
	original := strings.Repeat("CUSTOM ", 400)
	writeRuleFixtureFile(t, output, original)
	for _, max := range []string{"0", "-1", "0.5", "NaN", "Infinity", "", "9007199254740992", "10"} {
		ruleCLI(t, root, 2, "generate", "--max-tokens", max)
	}
	if readRuleFixtureFile(t, output) != original {
		t.Fatal("budget error altered content")
	}
	for _, input := range []string{"2000", "2e3", "0x7d0", " 2000 "} {
		if budget, err := parseRuleBudget(input); err != nil || budget != 2000 {
			t.Fatalf("budget %q: %d %v", input, budget, err)
		}
	}
}

func TestRulesOutputAndSourceSymlinks(t *testing.T) {
	root := ruleFixture(t)
	link := filepath.Join(root, "AGENTS.md")
	target := filepath.Join(root, "target.md")
	if err := os.WriteFile(target, []byte("Outside text\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("target.md", link); err != nil {
		t.Fatal(err)
	}
	state := ruleCLI(t, root, 0, "generate")
	realTarget, err := filepath.EvalSymlinks(target)
	if err != nil || state.ResolvedOutput != realTarget {
		t.Fatalf("resolvedOutput=%q, expected %q (%v)", state.ResolvedOutput, realTarget, err)
	}
	if dest, err := os.Readlink(link); err != nil || dest != "target.md" {
		t.Fatalf("output link changed: %q, %v", dest, err)
	}
	info, err := os.Stat(target)
	if err != nil || info.Mode().Perm() != 0600 || !strings.HasPrefix(readRuleFixtureFile(t, target), "Outside text\n") {
		t.Fatalf("target mode or external text changed: %v, %v", info, err)
	}
	if err := os.Symlink("missing.md", filepath.Join(root, "broken")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("rules/sections", filepath.Join(root, "section-dir")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("rules/config.yaml", filepath.Join(root, "config-link")); err != nil {
		t.Fatal(err)
	}
	for _, output := range []string{
		"broken", "config-link", "rules/config.yaml", "rules/sections", "rules/sections/alpha.md",
		"rules/sections/new/target.md", "section-dir/alpha.md", "section-dir/nested/file.md", "broken/child.md",
	} {
		ruleCLI(t, root, 2, "generate", "-o", output)
	}
	if _, err := os.Lstat(filepath.Join(root, "rules", "sections", "new")); !os.IsNotExist(err) {
		t.Fatalf("created directories in protected input: %v", err)
	}
	if err := os.Symlink("../../target.md", filepath.Join(root, "rules", "sections", "unsafe.md")); err != nil {
		t.Fatal(err)
	}
	ruleCLI(t, root, 2, "generate")
	ruleCLI(t, root, 2, "generate", "--profile", "narrow", "-o", "rules/sections/unsafe.md")
	if err := os.Rename(filepath.Join(root, "rules", "sections"), filepath.Join(root, "sections-backup")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../sections-backup", filepath.Join(root, "rules", "sections")); err != nil {
		t.Fatal(err)
	}
	ruleCLI(t, root, 2, "generate")
}

func TestRulesOutputConcurrentChange(t *testing.T) {
	root := ruleFixture(t)
	output := filepath.Join(root, "AGENTS.md")
	writeRuleFixtureFile(t, output, "old")
	state, err := readRulesOutput(output)
	if err != nil {
		t.Fatal(err)
	}
	writeRuleFixtureFile(t, output, "concurrent")
	if err := state.write("new"); err == nil || !strings.Contains(err.Error(), "changed concurrently") {
		t.Fatalf("stale output state: %v", err)
	}
	dir, err := os.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	if err := syscall.Flock(int(dir.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	ruleCLI(t, root, 2, "check", "--fix")
	if got := readRuleFixtureFile(t, output); got != "concurrent" {
		t.Fatalf("overwrote concurrent data: %q", got)
	}
	if tmp, err := filepath.Glob(filepath.Join(root, ".aiw-rules-*")); err != nil || len(tmp) != 0 {
		t.Fatalf("left temporary files: %v, %v", tmp, err)
	}
}
