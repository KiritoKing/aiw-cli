package aiw

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func (s contextStore) renderInto(d contextData, files map[string][]byte) {
	files["index.md"] = []byte(s.renderIndex(d, files))
	files["decisions.md"] = []byte(renderContextDecisions(d.Decisions.Items))
}

func contextLine(value string) string {
	return strings.Join(strings.Fields(value), " ")
}

func contextFallback(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

func contextClip(value string, limit int) string {
	runes := []rune(contextLine(value))
	if len(runes) <= limit {
		return string(runes)
	}
	if limit == 0 {
		return ""
	}
	return string(runes[:limit-1]) + "…"
}

type contextIndexDensity struct {
	repos, requirements, openItems, lineRunes int
}

func (s contextStore) renderIndex(d contextData, pending map[string][]byte) string {
	var index string
	for _, density := range []contextIndexDensity{
		{len(d.State.Repos), 5, 6, 400},
		{12, 4, 4, 160},
		{4, 2, 2, 80},
		{0, 0, 0, 40},
	} {
		index = s.renderIndexAtDensity(d, pending, density)
		if len(index) <= s.cfg.Context.IndexMaxBytes {
			n, err := countRulesTokens(index, "o200k_base")
			if err == nil && n <= s.cfg.Context.IndexMaxTokens {
				return index
			}
		}
	}
	return index
}

func (s contextStore) renderIndexAtDensity(d contextData, pending map[string][]byte, density contextIndexDensity) string {
	state := d.State
	line := func(value string) string { return contextClip(value, density.lineRunes) }
	var b strings.Builder
	fmt.Fprintf(&b, "# Change Context · %s\n\n", contextFallback(contextClip(state.Title, min(160, density.lineRunes)), "Untitled"))
	fmt.Fprintf(&b, "Updated %s · L0 routing brief\n\n", contextFallback(line(state.UpdatedAt), "—"))
	fmt.Fprintf(&b, "## Goal and focus\n\n- Goal: %s\n- Stage: %s\n- Focus: %s\n",
		contextFallback(line(state.Goal), "—"), line(state.Stage), contextFallback(line(state.Focus), "—"))
	if len(state.Requirements) > 0 {
		fmt.Fprintf(&b, "\nRequirements (%d)\n", len(state.Requirements))
		for _, item := range state.Requirements[:min(density.requirements, len(state.Requirements))] {
			fmt.Fprintf(&b, "- %s [%s] %s\n", item.ID, item.Status, line(item.Title))
		}
	}
	b.WriteString("\n## Repositories\n\n")
	var references []string
	shown := 0
	for _, name := range sortedContextKeys(state.Repos) {
		repo := state.Repos[name]
		if shown == density.repos {
			break
		}
		shown++
		if repo.Status == "reference" {
			references = append(references, contextClip(name, 80))
			continue
		}
		fmt.Fprintf(&b, "- %s [%s", name, repo.Status)
		if repo.External {
			b.WriteString(", external")
		}
		b.WriteString("]")
		if repo.Branch != "" {
			fmt.Fprintf(&b, " `%s`", contextClip(repo.Branch, 100))
		}
		if repo.TargetBranch != "" {
			fmt.Fprintf(&b, " → `%s`", contextClip(repo.TargetBranch, 100))
		}
		slice := filepath.Join("repos", name+".md")
		if _, ok := pending[slice]; ok || s.hasContextSlice(slice) {
			fmt.Fprintf(&b, " · `%s`", filepath.ToSlash(slice))
		}
		if summary := contextClip(repo.Summary, min(density.lineRunes, s.cfg.Context.RepoSummaryMaxRunes)); summary != "" {
			fmt.Fprintf(&b, " · %s", summary)
		}
		b.WriteByte('\n')
	}
	if len(references) > 0 {
		fmt.Fprintf(&b, "- Reference: %s\n", strings.Join(references, ", "))
	}
	if shown < len(state.Repos) {
		fmt.Fprintf(&b, "- %d additional repositories · see `state.json` or recall by name.\n", len(state.Repos)-shown)
	}
	if len(state.Repos) == 0 {
		b.WriteString("No repositories recorded.\n")
	}
	active := activeContextItems(state.OpenItems)
	fmt.Fprintf(&b, "\n## Open items (%d)\n\n", len(active))
	for _, item := range active[:min(density.openItems, len(active))] {
		fmt.Fprintf(&b, "- %s [%s] %s\n", item.ID, item.Status, line(item.Title))
	}
	activeDecisions := 0
	for _, d := range d.Decisions.Items {
		if d.Status == "active" {
			activeDecisions++
		}
	}
	fmt.Fprintf(&b, "\n## Recall\n\n- Repos and topics (%d): `aiw context recall --repo <name>` / `--topic <slug>`\n", len(state.Topics))
	fmt.Fprintf(&b, "- Assets (%d): `aiw context recall --kind <csv>`\n", len(d.Assets.Items))
	fmt.Fprintf(&b, "- Active decisions (%d/%d): `aiw context recall --decisions active`\n", activeDecisions, len(d.Decisions.Items))
	b.WriteString("- Requirements and blockers: `aiw context recall --requirements --open-items`\n")
	b.WriteString("- Search or recent events: `aiw context recall --query <keyword>` / `--history`\n")
	return b.String()
}

func (s contextStore) hasContextSlice(member string) bool {
	p, err := s.path(member)
	if err != nil {
		return false
	}
	info, err := os.Lstat(p)
	return err == nil && info.Mode().IsRegular()
}

func activeContextItems(items []contextItem) []contextItem {
	active := []contextItem{}
	for _, item := range items {
		if item.Status == "open" || item.Status == "blocked" {
			active = append(active, item)
		}
	}
	return active
}

func renderContextDecisions(items []contextDecision) string {
	var b strings.Builder
	b.WriteString("# Change decisions\n\n")
	for _, status := range []string{"active", "superseded"} {
		fmt.Fprintf(&b, "## %s\n\n", status)
		for _, d := range items {
			if d.Status != status {
				continue
			}
			fmt.Fprintf(&b, "### %s · %s\n\n- Date: %s\n- Scope: %s\n- Durability: %s\n- Decision: %s\n",
				d.ID, contextLine(d.Title), d.Date, strings.Join(d.Scope, ", "), d.Durability, d.Decision)
			if d.Rationale != "" {
				fmt.Fprintf(&b, "- Rationale: %s\n", d.Rationale)
			}
			if d.Supersedes != "" {
				fmt.Fprintf(&b, "- Supersedes: %s\n", d.Supersedes)
			}
			if d.SupersededBy != "" {
				fmt.Fprintf(&b, "- Superseded by: %s\n", d.SupersededBy)
			}
			for _, url := range d.SourceURLs {
				fmt.Fprintf(&b, "- Source: %s\n", url)
			}
			b.WriteByte('\n')
		}
	}
	return b.String()
}
