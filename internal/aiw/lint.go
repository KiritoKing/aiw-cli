package aiw

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

var errLintBlocked = errors.New("lint found blocking findings")
var errLintIncomplete = errors.New("lint could not complete; see findings")

type lintOptions struct {
	fix                                   bool
	agentsTokens, skillLines, skillTokens int
}

type lintFinding struct {
	ID       string `json:"id"`
	Severity string `json:"severity"`
	Path     string `json:"path"`
	Message  string `json:"message"`
	Fixable  bool   `json:"fixable,omitempty"`
}

type lintReport struct {
	Findings     []lintFinding `json:"findings"`
	Fixed        []string      `json:"fixed"`
	P0           int           `json:"p0"`
	P1           int           `json:"p1"`
	Incomplete   bool          `json:"incomplete"`
	Encoding     string        `json:"encoding"`
	AgentsTokens int           `json:"agentsTokens"`
}

func (r *lintReport) add(id, severity, path, message string, fixable bool) {
	r.Findings = append(r.Findings, lintFinding{id, severity, safeLintPath(path), message, fixable})
	if severity == "P0" {
		r.P0++
	} else if severity == "P1" {
		r.P1++
	}
}

func (r *lintReport) fail(path string) {
	r.Incomplete = true
	r.add("scan-incomplete", "ERROR", path, "cannot safely read or validate this path", false)
}

func safeLintPath(path string) string {
	if len(contextSecretKinds(path)) != 0 || redactCredentials(path) != path || strings.IndexFunc(path, func(r rune) bool { return r < 32 || r == 127 }) >= 0 {
		return "[redacted]"
	}
	return filepath.ToSlash(path)
}

func (r commandEnv) lint(opts lintOptions) error {
	report := lintReport{Findings: []lintFinding{}, Fixed: []string{}, Encoding: "o200k_base"}
	if opts.agentsTokens <= 0 || opts.skillLines <= 0 || opts.skillTokens <= 0 {
		report.Incomplete = true
		report.add("invalid-limits", "ERROR", ".", "lint limits must be positive", false)
	} else if root, err := projectRoot(r.Cwd); err != nil {
		report.fail("aiw.yaml")
	} else {
		r.verbose = nil // Git errors and directory paths must never bypass the lint report.
		r.scanLint(root, opts, &report)
	}
	if r.jsonOutput {
		if err := r.writeJSON(report); err != nil {
			return err
		}
	} else {
		for _, finding := range report.Findings {
			fmt.Fprintf(r.Out, "%s %s %s: %s\n", finding.Severity, finding.ID, finding.Path, finding.Message)
		}
		fmt.Fprintf(r.Out, "P0: %d, P1: %d, fixed: %d\n", report.P0, report.P1, len(report.Fixed))
	}
	if report.Incomplete {
		return errLintIncomplete
	}
	if report.P0 > 0 {
		return errLintBlocked
	}
	return nil
}

func (r commandEnv) scanLint(root string, opts lintOptions, report *lintReport) {
	var cfg ProjectConfig
	if gitRoot, err := r.gitRoot(root); err != nil || gitRoot != root {
		report.fail(".git")
	}
	config, err := lintRead(root, "aiw.yaml")
	if err != nil || decodeYAML(config, &cfg) != nil || cfg.Version != 1 || cfg.Base == "" || cfg.Name == "" {
		report.fail("aiw.yaml")
	}
	branch, err := r.branch(root)
	if err != nil {
		report.fail(".git")
	}
	if branch != "" && (branch == "main" || branch == "master" || branch == cfg.Base) {
		raw, err := lintRead(root, ".aiw/change.yaml")
		if err != nil && !os.IsNotExist(err) {
			report.fail(".aiw/change.yaml")
		} else if err == nil {
			var spec ChangeSpec
			if len(bytes.TrimSpace(raw)) != 0 && yaml.Unmarshal(raw, &spec) != nil {
				report.add("main-change-selection", "P0", ".aiw/change.yaml", "main branch contains an invalid Change selection", false)
			} else if len(spec.Repos) != 0 {
				report.add("main-change-selection", "P0", ".aiw/change.yaml", "main branch has a nonempty Change selection", false)
			}
		}
	}

	if !cfg.Context.Enabled {
		report.add("context-disabled", "P1", "aiw.yaml", "consider enabling context.enabled for Change handoff", false)
	}
	for _, field := range []string{"psm", "runtime"} {
		missing := 0
		for _, repo := range cfg.Repos {
			switch value := repo.Metadata[field].(type) {
			case nil:
				missing++
			case string:
				if strings.TrimSpace(value) == "" {
					missing++
				}
			case []any:
				if len(value) == 0 {
					missing++
				}
			case map[string]any:
				if len(value) == 0 {
					missing++
				}
			}
		}
		if missing != 0 {
			report.add("metadata-"+field, "P1", "aiw.yaml", fmt.Sprintf("%d repo(s) lack metadata.%s", missing, field), false)
		}
	}
	if lintExists(root, "HANDOFF.md", report) && lintExists(root, ".aiw/context", report) {
		report.add("duplicate-handoff", "P1", "HANDOFF.md", "HANDOFF.md coexists with active Change Context; review the source of truth", false)
	}
	for _, path := range []string{".openviking/config.json", ".openviking/source-baseline.json"} {
		if !lintExists(root, path, report) {
			report.add("openviking-missing", "P1", path, "optional OpenViking integration file is missing", false)
		}
	}
	r.lintFiles(root, opts, report)
	lintVersion(root, report)
	lintAgents(root, config, cfg, opts, report)
}

func lintRead(root, rel string) ([]byte, error) {
	path, err := contextSafePath(root, filepath.FromSlash(rel))
	if err != nil {
		return nil, err
	}
	return readContextRegular(path)
}

func lintExists(root, rel string, report *lintReport) bool {
	path, err := contextSafePath(root, filepath.FromSlash(rel))
	if err != nil {
		report.fail(rel)
		return false
	}
	_, err = os.Lstat(path)
	if err != nil && !os.IsNotExist(err) {
		report.fail(rel)
	}
	return err == nil
}

func (r commandEnv) lintFiles(root string, opts lintOptions, report *lintReport) {
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if r.ctx.Err() != nil {
			return r.ctx.Err()
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if walkErr != nil {
			report.fail(rel)
			return nil
		}
		if entry.IsDir() {
			switch entry.Name() {
			case ".git", "node_modules", "vendor", "dist", "build", ".cache":
				if rel != "." {
					return filepath.SkipDir
				}
			}
			if rel == "repos" {
				return filepath.SkipDir
			}
			return nil
		}
		if rel == ".git" || rel == "repos" || strings.HasPrefix(rel, "repos/") {
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			// Do not follow links across repository or filesystem boundaries.
			switch rel {
			case "AGENTS.md", "aiw.yaml", ".agents", ".aiw", ".openviking", ".agents/skills", ".agents/mcp.json", ".aiw/change.yaml", ".aiw/context":
				report.fail(rel)
			}
			return nil
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		raw, err := lintRead(root, rel)
		if err != nil {
			report.fail(rel)
			return nil
		}
		if len(contextSecretKinds(rel)) > 0 || lintCredential(raw, rel) {
			report.add("credential", "P0", rel, "suspected credential detected; inspect locally and rotate/remove as appropriate", false)
		}
		if entry.Name() == "SKILL.md" {
			lintSkill(root, rel, raw, opts, report)
		}
		if rel == ".agents/mcp.json" {
			lintMCP(raw, report)
		}
		name := strings.ToLower(entry.Name())
		if (strings.Contains(name, "teardown") || strings.Contains(name, "cleanup")) && bareTest.Match(raw) {
			report.add("silent-teardown-test", "P1", rel, "bare test command can fail without a diagnostic; add an explicit failure message", false)
		}
		return nil
	})
	if err != nil {
		report.fail(".")
	}
}

var bareTest = regexp.MustCompile(`(?m)^[ \t]*test[ \t]+[^\r\n;&|]+[ \t]*$`)
var httpCredential = regexp.MustCompile(`(?i)https?://[^\s/'"<>]+@`)
var credentialAssignment = regexp.MustCompile(`(?mi)^[\t ]*(?:export[\t ]+)?["']?([A-Za-z0-9_-]+)["']?[\t ]*[:=][\t ]*["']?([^\r\n"'#]+)`)
var credentialKey = regexp.MustCompile(`(?i)(?:^|[-_])(?:token|access[-_]?token|refresh[-_]?token|auth[-_]?token|secret|client[-_]?secret|secret[-_]?key|password|passwd|credentials?|api[-_]?key|access[-_]?key|private[-_]?key|authorization|cookie)$`)

func lintCredential(data []byte, rel string) bool {
	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return false
	}
	if len(contextFileSecretKinds(rel, data)) != 0 || httpCredential.Match(data) {
		return true
	}
	switch strings.ToLower(filepath.Ext(rel)) {
	case ".env", ".yaml", ".yml", ".json", ".sh":
		for _, match := range credentialAssignment.FindAllSubmatch(data, -1) {
			if credentialKey.Match(match[1]) && literalCredential(string(match[2])) {
				return true
			}
		}
	}
	if strings.HasPrefix(filepath.Base(rel), ".env.") {
		for _, match := range credentialAssignment.FindAllSubmatch(data, -1) {
			if credentialKey.Match(match[1]) && literalCredential(string(match[2])) {
				return true
			}
		}
	}
	var parsed any
	switch strings.ToLower(filepath.Ext(rel)) {
	case ".json":
		return json.Unmarshal(data, &parsed) == nil && structuredCredentialState(parsed, false)
	case ".jsonl":
		for _, line := range bytes.Split(data, []byte("\n")) {
			if json.Unmarshal(line, &parsed) == nil && structuredCredentialState(parsed, false) {
				return true
			}
		}
	case ".yaml", ".yml":
		return yaml.Unmarshal(data, &parsed) == nil && structuredCredentialState(parsed, false)
	}
	return false
}

func literalCredential(text string) bool {
	text = strings.TrimSpace(text)
	return text != "" && text != "null" && text != "~" && !strings.HasPrefix(text, "$") && !strings.HasPrefix(text, "{{")
}

func structuredCredentialState(value any, empty bool) bool {
	switch value := value.(type) {
	case map[string]any:
		for key, child := range value {
			if credentialKey.MatchString(key) {
				switch text := child.(type) {
				case nil:
					if empty {
						return true
					}
				case string:
					text = strings.TrimSpace(text)
					if empty && text == "" {
						return true
					}
					if !empty && literalCredential(text) {
						return true
					}
				}
			}
			if structuredCredentialState(child, empty) {
				return true
			}
		}
	case []any:
		for _, child := range value {
			if structuredCredentialState(child, empty) {
				return true
			}
		}
	}
	return false
}

func lintMCP(raw []byte, report *lintReport) {
	var config map[string]any
	if json.Unmarshal(raw, &config) != nil || config == nil {
		report.fail(".agents/mcp.json")
		return
	}
	if structuredCredentialState(config, true) {
		report.add("mcp-empty-credential", "P0", ".agents/mcp.json", "MCP has an empty credential field; remove the dead configuration or supply a secure reference", false)
	}
}

func lintSkill(root, rel string, raw []byte, opts lintOptions, report *lintReport) {
	for parent := filepath.Dir(rel); ; parent = filepath.Dir(parent) {
		outer, err := contextSafePath(root, filepath.Join(parent, "SKILL.md"))
		if err != nil {
			report.fail(rel)
			break
		}
		if parent != filepath.Dir(rel) {
			if info, err := os.Lstat(outer); err == nil && info.Mode().IsRegular() {
				report.add("nested-skill", "P0", rel, "SKILL.md nested inside another skill", false)
				break
			}
		}
		if parent == "." {
			break
		}
	}
	lines := bytes.Count(raw, []byte("\n"))
	if len(raw) != 0 && !bytes.HasSuffix(raw, []byte("\n")) {
		lines++
	}
	tokens, err := countRulesTokens(string(raw), "o200k_base")
	if err != nil || !utf8.Valid(raw) {
		report.fail(rel)
		return
	}
	if lines > opts.skillLines || tokens > opts.skillTokens {
		report.add("skill-budget", "P1", rel, fmt.Sprintf("%d lines / %d o200k_base tokens; limits %d / %d", lines, tokens, opts.skillLines, opts.skillTokens), false)
	}
}

const lintMinimumVersion = "1.0.0"

var toolchainVersion = regexp.MustCompile(`(?m)^\s*(?:export\s+)?AIW_VERSION\s*=\s*["']?([^\s"'#]+)`)
var numericVersion = regexp.MustCompile(`^v?(\d+)\.(\d+)\.(\d+)(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?$`)

func currentLintVersion(version string) bool {
	got, min := numericVersion.FindStringSubmatch(version), numericVersion.FindStringSubmatch(lintMinimumVersion)
	if got == nil {
		return false
	}
	for i := 1; i <= 3; i++ {
		a, errA := strconv.Atoi(got[i])
		b, errB := strconv.Atoi(min[i])
		if errA != nil || errB != nil {
			return false
		}
		if a != b {
			return a > b
		}
	}
	return !strings.Contains(version, "-")
}

func lintVersion(root string, report *lintReport) {
	found := false
	if raw, err := lintRead(root, ".aiw/aiw-toolchain.env"); err == nil {
		found = true
		match := toolchainVersion.FindSubmatch(raw)
		if match == nil || !currentLintVersion(string(match[1])) {
			report.add("aiw-version", "P1", ".aiw/aiw-toolchain.env", "AIW version lock is missing, invalid or older than "+lintMinimumVersion, false)
		}
	} else if !os.IsNotExist(err) {
		report.fail(".aiw/aiw-toolchain.env")
	}
	if raw, err := lintRead(root, "package.json"); err == nil {
		var pkg struct {
			Dependencies    map[string]string
			DevDependencies map[string]string
		}
		if json.Unmarshal(raw, &pkg) != nil {
			report.fail("package.json")
		} else {
			for _, deps := range []map[string]string{pkg.Dependencies, pkg.DevDependencies} {
				if version, ok := deps["@chlrc/aiw"]; ok {
					found = true
					if !currentLintVersion(version) {
						report.add("aiw-version", "P1", "package.json", "AIW requires an exact version at least "+lintMinimumVersion, false)
					}
				}
			}
		}
	} else if !os.IsNotExist(err) {
		report.fail("package.json")
	}
	if raw, err := lintRead(root, "package-lock.json"); err == nil {
		type lockedPackage struct {
			Version string `json:"version"`
		}
		var lock struct {
			Packages     map[string]lockedPackage
			Dependencies map[string]lockedPackage
		}
		if json.Unmarshal(raw, &lock) != nil {
			report.fail("package-lock.json")
		} else {
			pkg, ok := lock.Packages["node_modules/@chlrc/aiw"]
			if !ok {
				pkg, ok = lock.Dependencies["@chlrc/aiw"]
			}
			if ok {
				found = true
				if !currentLintVersion(pkg.Version) {
					report.add("aiw-version", "P1", "package-lock.json", "locked AIW package is older than "+lintMinimumVersion, false)
				}
			}
		}
	} else if !os.IsNotExist(err) {
		report.fail("package-lock.json")
	}
	if !found {
		report.add("aiw-version", "P1", "aiw.yaml", "no AIW toolchain or npm version lock found", false)
	}
}

func lintAgents(root string, config []byte, cfg ProjectConfig, opts lintOptions, report *lintReport) {
	const rel = "AGENTS.md"
	path := filepath.Join(root, rel)
	if _, err := contextSafePath(root, rel); err != nil {
		report.fail(rel)
		return
	}
	state, err := readRulesOutput(path)
	if err != nil || state.target != path {
		report.fail(rel)
		return
	}
	spans, err := parseManagedRules(state.text)
	if err != nil {
		report.add("global-managed-block", "P0", rel, "global managed-section markers are malformed", false)
	}
	start, end := strings.Index(state.text, agentStart), strings.Index(state.text, agentEnd)
	if start >= 0 && end > start {
		for _, span := range spans {
			if span.start < end+len(agentEnd) && span.end > start {
				report.add("global-managed-block", "P0", rel, "global managed-section overlaps the AIW block; review ownership", false)
				break
			}
		}
	}
	if lintCredential([]byte(state.text), rel) {
		// The file may have changed since the directory scan.
		detected := false
		for _, finding := range report.Findings {
			if finding.ID == "credential" && finding.Path == rel {
				detected = true
				break
			}
		}
		if !detected {
			report.add("credential", "P0", rel, "suspected credential detected; inspect locally and rotate/remove as appropriate", false)
		}
	}
	tokens, err := countRulesTokens(state.text, "o200k_base")
	if err != nil {
		report.fail(rel)
		return
	}
	report.AgentsTokens = tokens
	rules := agentRules
	if cfg.Context.Enabled {
		rules += "\n\n" + agentContextRules
	}
	updated, err := updateAgentBlockWithRules([]byte(state.text), rules)
	if err != nil {
		report.add("agents-drift", "P0", rel, "AIW managed markers are malformed; review manually", false)
	} else if string(updated) != state.text {
		nextTokens, err := countRulesTokens(string(updated), "o200k_base")
		canFix := err == nil && nextTokens <= opts.agentsTokens
		if opts.fix && canFix && report.P0 == 0 && !report.Incomplete {
			latest, err := lintRead(root, "aiw.yaml")
			if err != nil || !bytes.Equal(latest, config) || state.write(string(updated)) != nil {
				report.fail(rel)
			} else {
				report.Fixed = append(report.Fixed, "agents-drift")
				report.AgentsTokens = nextTokens
				return
			}
		}
		report.add("agents-drift", "P0", rel, "AIW managed block is missing or differs from the current template", canFix)
	}
	if tokens > opts.agentsTokens {
		report.add("agents-budget", "P0", rel, fmt.Sprintf("%d o200k_base tokens exceeds limit %d", tokens, opts.agentsTokens), false)
	}
}
