package aiw

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"
)

type contextCheck struct {
	Status   string         `json:"status"`
	Errors   []string       `json:"errors"`
	Warnings []string       `json:"warnings"`
	Metrics  contextMetrics `json:"metrics"`
	Unsafe   bool           `json:"-"`
}

type contextMetrics struct {
	IndexBytes  int `json:"index_bytes"`
	IndexTokens int `json:"index_tokens"`
	MaxBytes    int `json:"max_bytes"`
	MaxTokens   int `json:"max_tokens"`
	Assets      int `json:"assets"`
	Decisions   int `json:"decisions"`
	Repos       int `json:"repos"`
}

func checkChangeContext(r commandEnv, root string, cfg ProjectConfig) contextCheck {
	s := newContextStore(r, root, cfg)
	return s.check(s.cfg.Context.IndexMaxTokens, s.cfg.Context.IndexMaxBytes)
}

func (s contextStore) check(maxTokens, maxBytes int) contextCheck {
	report := contextCheck{
		Errors: []string{}, Warnings: []string{},
		Metrics: contextMetrics{MaxTokens: maxTokens, MaxBytes: maxBytes},
	}
	report.Errors = append(report.Errors, s.scanContext()...)
	report.Unsafe = len(report.Errors) != 0

	d, err := s.load()
	if err != nil {
		report.Errors = append(report.Errors, err.Error())
	} else {
		report.Metrics.Assets = len(d.Assets.Items)
		report.Metrics.Decisions = len(d.Decisions.Items)
		report.Metrics.Repos = len(d.State.Repos)
		report.Errors = append(report.Errors, validateContextData(d)...)
		for _, name := range sortedContextKeys(d.State.Repos) {
			n := utf8.RuneCountInString(d.State.Repos[name].Summary)
			if n > s.cfg.Context.RepoSummaryMaxRunes {
				report.Errors = append(report.Errors, fmt.Sprintf("repo %s summary has %d runes; limit is %d",
					safeContextLabel(name), n, s.cfg.Context.RepoSummaryMaxRunes))
			}
		}
		for _, slug := range sortedContextKeys(d.State.Topics) {
			if !safeKey.MatchString(slug) {
				continue
			}
			if _, err := s.read(filepath.Join("topics", slug+".md")); err != nil {
				report.Errors = append(report.Errors, fmt.Sprintf("topic %s is missing a readable Markdown slice", safeContextLabel(slug)))
			}
		}
		if _, err := s.timeline(); err != nil {
			report.Errors = append(report.Errors, err.Error())
		}
		s.checkContextViews(d, &report)
		s.checkRepoCoverage(d, &report)
	}
	report.Status = "ok"
	if len(report.Errors) > 0 {
		report.Status = "failed"
	}
	return report
}

func (s contextStore) checkContextViews(d contextData, report *contextCheck) {
	expected := map[string][]byte{}
	s.renderInto(d, expected)
	for _, name := range []string{"index.md", "decisions.md"} {
		raw, err := s.read(name)
		if err != nil {
			report.Errors = append(report.Errors, name+" missing or unreadable; run aiw context rebuild")
			continue
		}
		if !bytes.Equal(raw, expected[name]) {
			report.Errors = append(report.Errors, name+" has drifted from JSON truth; run aiw context rebuild")
		}
		if name != "index.md" {
			continue
		}
		report.Metrics.IndexBytes = len(raw)
		if len(raw) > report.Metrics.MaxBytes {
			report.Errors = append(report.Errors, fmt.Sprintf("index.md exceeds byte budget: %d > %d", len(raw), report.Metrics.MaxBytes))
		}
		tokens, err := countRulesTokens(string(raw), "o200k_base")
		if err != nil {
			report.Errors = append(report.Errors, "index.md: "+err.Error())
		} else {
			report.Metrics.IndexTokens = tokens
			if tokens > report.Metrics.MaxTokens {
				report.Errors = append(report.Errors, fmt.Sprintf("index.md exceeds o200k_base token budget: %d > %d", tokens, report.Metrics.MaxTokens))
			}
		}
	}
}

func (s contextStore) checkRepoCoverage(d contextData, report *contextCheck) {
	p, err := contextSafePath(s.root, filepath.Join(".aiw", "change.yaml"))
	if err == nil {
		if _, err = os.Lstat(p); os.IsNotExist(err) {
			return
		}
	}
	if err != nil {
		report.Warnings = append(report.Warnings, "cannot verify selected repo coverage from .aiw/change.yaml")
		return
	}
	spec, err := readSpec(s.root)
	if err != nil {
		report.Warnings = append(report.Warnings, "cannot verify selected repo coverage from .aiw/change.yaml")
		return
	}
	for _, name := range spec.Repos {
		if _, ok := d.State.Repos[name]; !ok {
			report.Warnings = append(report.Warnings, "selected repo "+safeContextLabel(name)+" has no context entry")
		}
	}
}

func (s contextStore) scanWritableContext() error {
	if problems := s.scanContext(); len(problems) > 0 {
		return errors.New(strings.Join(problems, "\n"))
	}
	return nil
}

func (s contextStore) scanContext() []string {
	root, err := contextSafePath(s.root, filepath.Join(".aiw", "context"))
	if err != nil {
		return []string{"cannot safely scan .aiw/context"}
	}
	info, err := os.Lstat(root)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil || !info.IsDir() {
		return []string{"cannot safely scan .aiw/context"}
	}
	var problems []string
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		rel, _ := filepath.Rel(root, path)
		label := safeContextLabel(rel)
		if hits := contextSecretKinds(rel); len(hits) != 0 {
			problems = append(problems, "suspected credential in context member name ("+strings.Join(hits, ", ")+")")
		}
		if err != nil {
			problems = append(problems, "unreadable context member "+label)
			return nil
		}
		if entry.IsDir() {
			return nil
		}
		raw, err := s.read(rel)
		if err != nil {
			problems = append(problems, "cannot safely read context member "+label)
		} else if hits := contextFileSecretKinds(rel, raw); len(hits) > 0 {
			problems = append(problems, "suspected credential ("+strings.Join(hits, ", ")+") in "+label)
		}
		return nil
	})
	if err != nil {
		problems = append(problems, "cannot scan .aiw/context")
	}
	return problems
}

func safeContextLabel(value string) string {
	if len(contextSecretKinds(value)) != 0 {
		return "[redacted]"
	}
	return terminalLabel(value)
}

func validateContextData(d contextData) []string {
	var problems []string
	add := func(message string, args ...any) { problems = append(problems, fmt.Sprintf(message, args...)) }
	checkItems := func(kind string, items []contextItem, statuses []string) {
		seen := map[string]bool{}
		for _, item := range items {
			id := safeContextLabel(item.ID)
			if !safeKey.MatchString(item.ID) || seen[item.ID] {
				add("invalid or duplicate %s ID %q", kind, id)
			}
			seen[item.ID] = true
			if strings.TrimSpace(item.Title) == "" || !slices.Contains(statuses, item.Status) {
				add("invalid %s title or status for %q", kind, id)
			}
		}
	}
	checkItems("requirement", d.State.Requirements, contextRequirementStatuses)
	checkItems("open-item", d.State.OpenItems, contextOpenStatuses)
	for _, name := range sortedContextKeys(d.State.Repos) {
		if !safeKey.MatchString(name) || !slices.Contains(contextRepoStatuses, d.State.Repos[name].Status) {
			add("invalid repo name or status for %q", safeContextLabel(name))
		}
	}
	for _, slug := range sortedContextKeys(d.State.Topics) {
		topic := d.State.Topics[slug]
		if !safeKey.MatchString(slug) || slug != topic.Slug || strings.TrimSpace(topic.Title) == "" {
			add("invalid topic slug or title for %q", safeContextLabel(slug))
		}
	}
	ids, urls := map[string]bool{}, map[string]bool{}
	for _, asset := range d.Assets.Items {
		id := safeContextLabel(asset.ID)
		if !safeKey.MatchString(asset.ID) || ids[asset.ID] {
			add("invalid or duplicate asset ID %q", id)
		}
		ids[asset.ID] = true
		if asset.URL != "" && urls[asset.URL] {
			add("duplicate asset URL for %q", id)
		}
		urls[asset.URL] = true
		if strings.TrimSpace(asset.Title) == "" || !slices.Contains(contextAssetKinds, asset.Kind) {
			add("invalid asset title or kind for %q", id)
		}
	}
	problems = append(problems, validateContextDecisions(d.Decisions.Items)...)
	return problems
}

func validateContextDecisions(items []contextDecision) []string {
	byID := make(map[string]contextDecision, len(items))
	var problems []string
	for _, item := range items {
		id := safeContextLabel(item.ID)
		if _, exists := byID[item.ID]; !safeKey.MatchString(item.ID) || exists {
			problems = append(problems, fmt.Sprintf("invalid or duplicate decision ID %q", id))
		}
		byID[item.ID] = item
		if strings.TrimSpace(item.Title) == "" || strings.TrimSpace(item.Decision) == "" ||
			!slices.Contains(contextDecisionStatuses, item.Status) || !slices.Contains(contextDurabilities, item.Durability) {
			problems = append(problems, fmt.Sprintf("invalid decision title, conclusion, status or durability for %q", id))
		}
	}
	for _, item := range items {
		old, successor := byID[item.Supersedes], byID[item.SupersededBy]
		if item.Supersedes != "" && (old.ID == "" || old.ID == item.ID || old.Status != "superseded" || old.SupersededBy != item.ID) {
			problems = append(problems, fmt.Sprintf("invalid supersedes link for decision %q", safeContextLabel(item.ID)))
		}
		if item.SupersededBy != "" && (successor.ID == "" || successor.ID == item.ID || successor.Supersedes != item.ID || item.Status != "superseded") {
			problems = append(problems, fmt.Sprintf("invalid superseded_by link for decision %q", safeContextLabel(item.ID)))
		}
	}
	visited := map[string]string{}
	for _, item := range items {
		for id := item.ID; id != ""; id = byID[id].Supersedes {
			if prior, ok := visited[id]; ok {
				if prior == item.ID {
					problems = append(problems, fmt.Sprintf("supersedes cycle at decision %q", safeContextLabel(id)))
				}
				break
			}
			visited[id] = item.ID
		}
	}
	return problems
}

func sortedContextKeys[T any](values map[string]T) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
