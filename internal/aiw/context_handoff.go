package aiw

import (
	"errors"
	"fmt"
	"html"
	"strings"
)

// A handoff is a projection, never a second editable copy of Change state.
// Keep links, raw notes, local paths and actor metadata out of the projection.
type contextHandoff struct {
	Title        string            `json:"title"`
	Goal         string            `json:"goal"`
	Stage        string            `json:"stage"`
	Focus        string            `json:"focus"`
	UpdatedAt    string            `json:"updated_at"`
	Next         string            `json:"next,omitempty"`
	Requirements []contextItem     `json:"requirements"`
	OpenItems    []contextItem     `json:"open_items"`
	Repos        []handoffRepo     `json:"repos"`
	Decisions    []handoffDecision `json:"decisions"`
	Evidence     []handoffEvidence `json:"evidence"`
	Live         *handoffLive      `json:"live,omitempty"`
}

type handoffRepo struct {
	Name    string `json:"name"`
	Status  string `json:"status"`
	Summary string `json:"summary"`
}

type handoffDecision struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Decision string `json:"decision"`
}

type handoffEvidence struct {
	ID      string `json:"id"`
	Kind    string `json:"kind"`
	Title   string `json:"title"`
	Status  string `json:"status"`
	Summary string `json:"summary"`
}

type handoffLive struct {
	Ready         bool `json:"ready"`
	RootDirty     bool `json:"root_dirty"`
	BusinessCount int  `json:"business_count"`
	BusinessReady int  `json:"business_ready"`
	BusinessDirty int  `json:"business_dirty"`
}

func (s contextStore) handoff(next string, live bool) error {
	if err := (contextFields{"next": next}).checkSecrets(); err != nil {
		return err
	}
	d, err := s.load()
	if err != nil {
		return err
	}
	if err := rejectContextValueSecrets(d); err != nil {
		return err
	}
	if problems := validateContextData(d); len(problems) > 0 {
		return errors.New(strings.Join(problems, "\n"))
	}
	state := d.State
	h := contextHandoff{
		Title: state.Title, Goal: state.Goal, Stage: state.Stage, Focus: state.Focus,
		UpdatedAt: state.UpdatedAt, Next: next,
		Requirements: state.Requirements, OpenItems: activeContextItems(state.OpenItems),
		Repos: []handoffRepo{}, Decisions: []handoffDecision{}, Evidence: []handoffEvidence{},
	}
	for _, name := range sortedContextKeys(state.Repos) {
		repo := state.Repos[name]
		h.Repos = append(h.Repos, handoffRepo{Name: name, Status: repo.Status, Summary: repo.Summary})
	}
	for _, item := range d.Decisions.Items {
		if item.Status == "active" {
			h.Decisions = append(h.Decisions, handoffDecision{ID: item.ID, Title: item.Title, Decision: item.Decision})
		}
	}
	for _, asset := range d.Assets.Items {
		switch asset.Kind {
		case "report", "pipeline", "mr":
			h.Evidence = append(h.Evidence, handoffEvidence{
				ID: asset.ID, Kind: asset.Kind, Title: asset.Title, Status: asset.Status, Summary: asset.Summary,
			})
		}
	}
	if live {
		h.Live, err = s.handoffStatus(state.ChangeBranch)
		if err != nil {
			return err
		}
	}
	if s.env.jsonOutput {
		return s.env.writeJSON(h)
	}
	md := h.markdown()
	if err := rejectContextSecrets(md); err != nil {
		return err
	}
	_, err = fmt.Fprint(s.env.Out, md)
	return err
}

func (s contextStore) handoffStatus(branch string) (*handoffLive, error) {
	change, err := s.env.currentChange()
	if err != nil {
		return nil, err
	}
	if branch != change.Branch {
		return nil, errors.New("recorded Change branch does not match current branch")
	}
	rows, err := change.statusRows()
	if err != nil {
		return nil, err
	}
	if rows[0].Drift {
		return nil, errors.New("Change branch changed during handoff")
	}
	result := &handoffLive{Ready: rows[0].Ready, RootDirty: rows[0].State.Dirty, BusinessCount: len(rows) - 1}
	for _, row := range rows[1:] {
		if row.Ready {
			result.BusinessReady++
		}
		if row.State.Dirty {
			result.BusinessDirty++
		}
	}
	return result, nil
}

var handoffEscaper = strings.NewReplacer(
	"\\", "\\\\", "*", "\\*", "_", "\\_", "[", "\\[", "]", "\\]", "`", "\\`", "|", "\\|", "~", "\\~",
)

func handoffText(value string) string {
	return handoffEscaper.Replace(html.EscapeString(contextLine(terminalLabel(value))))
}

func (h contextHandoff) markdown() string {
	var b strings.Builder
	text := handoffText
	fmt.Fprintf(&b, "# Change handoff · %s\n\n", contextFallback(text(h.Title), "Untitled"))
	for _, field := range []struct{ label, value string }{
		{"Updated", h.UpdatedAt}, {"Goal", h.Goal}, {"Stage", h.Stage}, {"Focus", h.Focus}, {"Next", h.Next},
	} {
		if v := text(field.value); v != "" {
			fmt.Fprintf(&b, "- %s: %s\n", field.label, v)
		}
	}
	section := func(title string, count int) {
		fmt.Fprintf(&b, "\n## %s (%d)\n\n", title, count)
		if count == 0 {
			b.WriteString("None recorded.\n")
		}
	}
	line := func(label, detail string) {
		fmt.Fprintf(&b, "- %s", label)
		if detail = text(detail); detail != "" {
			fmt.Fprintf(&b, " · %s", detail)
		}
		b.WriteByte('\n')
	}
	items := func(title string, entries []contextItem) {
		section(title, len(entries))
		for _, item := range entries {
			label := fmt.Sprintf("%s [%s] %s", text(item.ID), text(item.Status), text(item.Title))
			if item.Scope != "" {
				label += " (" + text(item.Scope) + ")"
			}
			line(label, item.Detail)
		}
	}
	items("Open items", h.OpenItems)
	items("Requirements", h.Requirements)
	section("Repositories", len(h.Repos))
	for _, repo := range h.Repos {
		line(fmt.Sprintf("%s [%s]", text(repo.Name), text(repo.Status)), repo.Summary)
	}
	section("Active decisions", len(h.Decisions))
	for _, d := range h.Decisions {
		line(text(d.ID)+" "+text(d.Title), d.Decision)
	}
	section("Recorded evidence", len(h.Evidence))
	for _, e := range h.Evidence {
		line(fmt.Sprintf("%s [%s] %s", text(e.ID), text(strings.TrimSpace(e.Kind+" "+e.Status)), text(e.Title)), e.Summary)
	}
	if l := h.Live; l != nil {
		fmt.Fprintf(&b, "\n## Live Change status\n\n- Ready: %t\n- Agent Repo dirty: %t\n", l.Ready, l.RootDirty)
		fmt.Fprintf(&b, "- Business worktrees: %d (%d ready, %d dirty)\n", l.BusinessCount, l.BusinessReady, l.BusinessDirty)
	}
	return b.String()
}
