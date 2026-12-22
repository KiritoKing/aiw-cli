package aiw

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

func newContextCommand(runEnv func(*cobra.Command) (commandEnv, error)) *cobra.Command {
	group := commandGroup("context", "Manage opt-in progressive Change context")
	group.PersistentFlags().Bool("json", false, "output machine-readable JSON")
	bind := func(action func(contextStore, *cobra.Command, []string) error) func(*cobra.Command, []string) error {
		return func(cmd *cobra.Command, args []string) error {
			r, err := runEnv(cmd)
			if err != nil {
				return err
			}
			root, err := projectRoot(r.Cwd)
			if err != nil {
				return err
			}
			if _, err := contextSafePath(root, "aiw.yaml"); err != nil {
				return err
			}
			cfg, err := r.loadProject(root)
			if err != nil {
				return err
			}
			if !cfg.Context.Enabled && cmd.Name() != "enable" {
				return errors.New("Change context is disabled; run aiw context enable or set context.enabled: true in aiw.yaml")
			}
			s := newContextStore(r, root, cfg)
			return s.withLock(func() error { return action(s, cmd, args) })
		}
	}

	var skipSkills bool
	enable := leaf("enable", "Enable Change context and synchronize project instructions", cobra.NoArgs,
		bind(func(s contextStore, _ *cobra.Command, _ []string) error { return s.enable(skipSkills) }))
	enable.Flags().BoolVar(&skipSkills, "skip-skills", false, "skip installing the Change context skills (aiw-context, aiw-archive-session)")
	group.AddCommand(enable)

	initFields := []string{"title", "goal", "stage", "focus"}
	init := leaf("init", "Initialize the active Change context", cobra.NoArgs,
		bind(func(s contextStore, cmd *cobra.Command, _ []string) error {
			return s.initialize(changedContextFlags(cmd, initFields))
		}))
	addContextStringFlags(init, initFields)
	group.AddCommand(init)

	var live bool
	brief := leaf("brief", "Read the L0 routing brief", cobra.NoArgs,
		bind(func(s contextStore, _ *cobra.Command, _ []string) error { return s.brief(live) }))
	brief.Flags().BoolVar(&live, "live", false, "include Git status for selected business worktrees")
	group.AddCommand(brief)

	var handoffLive bool
	var next string
	handoff := leaf("handoff", "Export a read-only Change handoff as Markdown or JSON", cobra.NoArgs,
		bind(func(s contextStore, cmd *cobra.Command, _ []string) error {
			if cmd.Flags().Changed("next") && strings.TrimSpace(next) == "" {
				return errors.New("--next requires a non-empty action")
			}
			return s.handoff(next, handoffLive)
		}))
	handoff.Flags().StringVar(&next, "next", "", "suggest a next action for this export only")
	handoff.Flags().BoolVar(&handoffLive, "live", false, "include readiness and dirty counts from change status")
	group.AddCommand(handoff)

	var o contextRecallOptions
	recall := leaf("recall", "Read selected context, documentation and archived slices", cobra.MaximumNArgs(1),
		bind(func(s contextStore, cmd *cobra.Command, args []string) error {
			if err := validateContextRecall(cmd, args, &o); err != nil {
				return err
			}
			return s.recall(o)
		}))
	f := recall.Flags()
	f.StringVar(&o.Repo, "repo", "", "read a repository slice")
	f.StringVar(&o.Topic, "topic", "", "read a topic slice")
	f.StringVar(&o.Kind, "kind", "", "filter assets by comma-separated kinds")
	f.StringVar(&o.Decisions, "decisions", "", "show active, superseded or all decisions")
	f.StringVar(&o.OpenItems, "open-items", "", "show active or all open items")
	f.Lookup("open-items").NoOptDefVal = "active"
	f.BoolVar(&o.Requirements, "requirements", false, "show requirements")
	f.StringVar(&o.Query, "query", "", "search context and documentation for a keyword")
	f.BoolVar(&o.IncludeDocs, "include-docs", true, "include configured docs in keyword search")
	f.BoolVar(&o.IncludeArchive, "include-archive", false, "include archived Markdown in keyword search")
	f.BoolVar(&o.Archives, "archives", false, "list archived Changes")
	f.StringVar(&o.Archive, "archive", "", "read the summary of an archive by ID")
	f.StringVar(&o.File, "file", "", "read this archive member instead of summary.md")
	f.BoolVar(&o.History, "history", false, "read recent timeline events")
	f.IntVar(&o.Limit, "limit", 15, "maximum number of history entries")
	group.AddCommand(recall)

	record := commandGroup("record", "Upsert context and append a timeline event")
	record.PersistentFlags().String("actor", "", "actor recording this milestone")
	record.PersistentFlags().String("harness", "", "agent harness recording this milestone")
	for kind, fields := range map[string][]string{
		"meta":        initFields,
		"requirement": {"id", "title", "detail", "status", "scope"},
		"open-item":   {"id", "title", "detail", "status", "scope"},
		"asset":       {"id", "kind", "title", "url", "scope", "status", "rev", "summary", "tags"},
		"decision":    {"id", "date", "status", "title", "decision", "rationale", "scope", "supersedes", "durability"},
		"repo":        {"name", "role", "branch", "target-branch", "status", "summary", "mr-url", "dev-task-url", "append-note"},
		"topic":       {"slug", "title", "summary", "body", "body-file"},
		"note":        {"ref", "summary"},
	} {
		addContextRecordCommand(record, kind, fields, bind)
	}
	group.AddCommand(record)

	group.AddCommand(leaf("rebuild", "Rebuild index.md and decisions.md from structured context", cobra.NoArgs,
		bind(func(s contextStore, _ *cobra.Command, _ []string) error { return s.rebuild() })))
	var maxTokens, maxBytes int
	check := leaf("check", "Check context integrity, credentials and L0 budgets", cobra.NoArgs,
		bind(func(s contextStore, cmd *cobra.Command, _ []string) error {
			tokens, bytes := s.cfg.Context.IndexMaxTokens, s.cfg.Context.IndexMaxBytes
			if cmd.Flags().Changed("max-tokens") {
				tokens = maxTokens
			}
			if cmd.Flags().Changed("max-bytes") {
				bytes = maxBytes
			}
			if tokens < 0 || bytes < 0 {
				return errors.New("context check budgets must be non-negative")
			}
			return s.reportCheck(s.check(tokens, bytes))
		}))
	check.Flags().IntVar(&maxTokens, "max-tokens", 0, "override the configured o200k_base token limit")
	check.Flags().IntVar(&maxBytes, "max-bytes", 0, "override the configured byte limit")
	group.AddCommand(check)
	group.AddCommand(leaf("promote-candidates", "List evidence-backed candidates for evergreen documentation", cobra.NoArgs,
		bind(func(s contextStore, _ *cobra.Command, _ []string) error { return s.promote() })))

	var a contextArchiveOptions
	archive := leaf("archive", "Freeze and verify an immutable Change context ZIP", cobra.NoArgs,
		bind(func(s contextStore, _ *cobra.Command, _ []string) error { return s.archive(a) }))
	archive.Flags().StringVar(&a.ID, "id", "", "archive identifier in YYYY-MM-slug format")
	archive.Flags().StringVar(&a.Outcome, "outcome", "", "final delivery outcome")
	archive.Flags().StringVar(&a.Promoted, "promoted", "", "items promoted to evergreen documentation")
	archive.Flags().BoolVar(&a.Force, "force", false, "proceed despite non-security context check failures")
	group.AddCommand(archive)
	return group
}

func validateContextRecall(cmd *cobra.Command, args []string, o *contextRecallOptions) error {
	if len(args) == 1 {
		if !cmd.Flags().Changed("open-items") || o.OpenItems != "active" || cmd.ArgsLenAtDash() >= 0 {
			return errors.New("unexpected argument; use --open-items[=active|all]")
		}
		o.OpenItems = args[0]
	}
	if cmd.Flags().Changed("open-items") && o.OpenItems != "active" && o.OpenItems != "all" {
		return errors.New("--open-items must be active or all")
	}
	if cmd.Flags().Changed("decisions") && o.Decisions != "all" && !slices.Contains(contextDecisionStatuses, o.Decisions) {
		return errors.New("--decisions must be active, superseded or all")
	}
	if cmd.Flags().Changed("kind") {
		kinds := splitContextCSV(o.Kind)
		if len(kinds) == 0 {
			return errors.New("--kind requires one or more asset kinds")
		}
		for _, kind := range kinds {
			if !slices.Contains(contextAssetKinds, kind) {
				return errors.New("--kind contains an unknown asset kind")
			}
		}
	}
	if o.Limit < 0 {
		return errors.New("--limit must be non-negative")
	}
	if o.File != "" && o.Archive == "" {
		return errors.New("--file requires --archive")
	}
	if o.IncludeArchive && strings.TrimSpace(o.Query) == "" {
		return errors.New("--include-archive requires --query")
	}
	return rejectContextSecrets(o.Repo, o.Topic, o.Query, o.Archive, o.File)
}

func addContextRecordCommand(record *cobra.Command, kind string, fields []string,
	bind func(func(contextStore, *cobra.Command, []string) error) func(*cobra.Command, []string) error,
) {
	cmd := leaf(kind, "Record "+kind, cobra.NoArgs, bind(func(s contextStore, cmd *cobra.Command, _ []string) error {
		values := changedContextFlags(cmd, fields)
		for _, name := range []string{"actor", "harness"} {
			values[name], _ = cmd.Flags().GetString(name)
		}
		if kind == "repo" && (cmd.Flags().Changed("external") || cmd.Flags().Changed("no-external")) {
			if cmd.Flags().Changed("external") && cmd.Flags().Changed("no-external") {
				return errors.New("use either --external or --no-external")
			}
			value, _ := cmd.Flags().GetBool("external")
			values["external"] = fmt.Sprint(value)
		}
		if kind == "decision" {
			urls, _ := cmd.Flags().GetStringArray("source-url")
			for _, url := range urls {
				if strings.ContainsAny(url, "\r\n") {
					return errors.New("--source-url must be a single line")
				}
			}
			values["source-url"] = strings.Join(urls, "\n")
		}
		return s.record(kind, values)
	}))
	addContextStringFlags(cmd, fields)
	if kind == "repo" {
		cmd.Flags().Bool("external", false, "mark the repo as external to the Agent Repo")
		cmd.Flags().Bool("no-external", false, "clear the external repository flag")
	}
	if kind == "decision" {
		cmd.Flags().StringArray("source-url", nil, "decision source URL (repeatable)")
	}
	if kind == "topic" {
		_ = cmd.MarkFlagFilename("body-file")
	}
	record.AddCommand(cmd)
}

func addContextStringFlags(cmd *cobra.Command, fields []string) {
	for _, name := range fields {
		description := strings.ReplaceAll(name, "-", " ")
		switch name {
		case "scope", "tags":
			description += " (comma-separated)"
		case "durability":
			description = "change_only or long_term"
		case "supersedes":
			description = "ID of a decision this entry replaces"
		case "body-file":
			description = "read Markdown body from a UTF-8 file"
		case "append-note":
			description = "append a dated note to the repository slice"
		}
		cmd.Flags().String(name, "", description)
	}
}

func changedContextFlags(cmd *cobra.Command, fields []string) contextFields {
	values := contextFields{}
	for _, name := range fields {
		if cmd.Flags().Changed(name) {
			values[name], _ = cmd.Flags().GetString(name)
		}
	}
	return values
}

func (s contextStore) enable(skipSkills bool) error {
	if err := s.enableProjectContext(); err != nil {
		return err
	}
	if err := syncAgentInstructions(s.root); err != nil {
		return err
	}
	if !skipSkills {
		r := s.env
		if r.jsonOutput {
			r.Out = r.ErrOut
		}
		if err := r.installContextSkill(s.root); err != nil {
			return err
		}
	}
	if s.env.jsonOutput {
		return s.env.writeJSON(map[string]any{"status": "ok", "enabled": true})
	}
	_, err := fmt.Fprintln(s.env.Out, "Change context enabled. Run aiw context init in your Change worktree.")
	return err
}

func (s contextStore) enableProjectContext() error {
	p, err := contextSafePath(s.root, "aiw.yaml")
	if err != nil {
		return err
	}
	info, err := os.Lstat(p)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("aiw.yaml must be a regular file")
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return err
	}
	cfg, err := s.env.parseProject(raw)
	if err != nil || cfg.Context.Enabled {
		return err
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return err
	}
	config := doc.Content[0]
	context := contextYAMLMappingValue(config, "context")
	if context.Kind == 0 || context.Tag == "!!null" {
		context.Kind, context.Tag, context.Value = yaml.MappingNode, "!!map", ""
	}
	if context.Kind != yaml.MappingNode {
		return errors.New("context configuration must be an explicit YAML mapping to enable it")
	}
	enabled := contextYAMLMappingValue(context, "enabled")
	enabled.Kind, enabled.Tag, enabled.Value = yaml.ScalarNode, "!!bool", "true"
	enabled.Style, enabled.Alias, enabled.Content = 0, nil, nil
	var result bytes.Buffer
	encoder := yaml.NewEncoder(&result)
	encoder.SetIndent(2)
	if err := encoder.Encode(&doc); err != nil {
		return err
	}
	if err := encoder.Close(); err != nil {
		return err
	}
	if _, err := s.env.parseProject(result.Bytes()); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(s.root, ".aiw-context-config-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := errors.Join(writeContextTemp(tmp, result.Bytes(), info.Mode().Perm()), tmp.Close()); err != nil {
		return err
	}
	if infoNow, err := os.Lstat(p); err != nil || !os.SameFile(info, infoNow) {
		return errors.New("aiw.yaml changed while enabling Change context")
	}
	if current, err := os.ReadFile(p); err != nil || !bytes.Equal(raw, current) {
		return errors.New("aiw.yaml changed while enabling Change context")
	}
	return os.Rename(tmp.Name(), p)
}

func contextYAMLMappingValue(mapping *yaml.Node, key string) *yaml.Node {
	for i := 0; i < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == key {
			return mapping.Content[i+1]
		}
	}
	value := &yaml.Node{}
	mapping.Content = append(mapping.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, value)
	return value
}

func (s contextStore) rebuild() error {
	if err := s.scanWritableContext(); err != nil {
		return err
	}
	d, err := s.load()
	if err != nil {
		return err
	}
	files := map[string][]byte{}
	s.renderInto(d, files)
	if err := s.writeFiles(files); err != nil {
		return err
	}
	return s.result("rebuilt Change context", files["index.md"], map[string]any{})
}

func (s contextStore) reportCheck(report contextCheck) error {
	if s.env.jsonOutput {
		if err := s.env.writeJSON(report); err != nil {
			return err
		}
	} else {
		fmt.Fprintf(s.env.Out, "Change context check %s (%d bytes, %d o200k_base tokens)\n",
			report.Status, report.Metrics.IndexBytes, report.Metrics.IndexTokens)
		for _, message := range report.Warnings {
			fmt.Fprintln(s.env.Out, "Warning:", message)
		}
		for _, message := range report.Errors {
			fmt.Fprintln(s.env.Out, "Error:", message)
		}
	}
	if report.Status == "failed" {
		return errors.New("Change context check failed")
	}
	return nil
}

type contextLiveRepo struct {
	Repo    string     `json:"repo"`
	Git     *GitStatus `json:"git,omitempty"`
	Missing bool       `json:"missing,omitempty"`
}

func (s contextStore) brief(live bool) error {
	index, err := s.read("index.md")
	if errors.Is(err, os.ErrNotExist) {
		p, pathErr := s.path("state.json")
		if pathErr != nil {
			return pathErr
		}
		if _, stateErr := os.Lstat(p); !os.IsNotExist(stateErr) {
			return errors.New("index.md missing; run aiw context rebuild")
		}
		message := "No Change context initialized. Run aiw context init."
		if s.env.jsonOutput {
			return s.env.writeJSON(map[string]any{"initialized": false, "message": message})
		}
		_, err := fmt.Fprintln(s.env.Out, message)
		return err
	}
	if err != nil {
		return err
	}
	if err := rejectContextSecrets(string(index)); err != nil {
		return err
	}
	var statuses []contextLiveRepo
	if live {
		statuses, err = s.liveRepos()
		if err != nil {
			return err
		}
	}
	if s.env.jsonOutput {
		d, err := s.load()
		if err != nil {
			return err
		}
		payload := contextBriefPayload(d, string(index))
		if live {
			payload["live_aiw_status"] = statuses
		}
		if err := rejectContextValueSecrets(payload); err != nil {
			return err
		}
		return s.env.writeJSON(payload)
	}
	if _, err := s.env.Out.Write(index); err != nil {
		return err
	}
	if live {
		fmt.Fprintln(s.env.Out, "\n## Live business worktrees")
		for _, status := range statuses {
			if status.Missing {
				fmt.Fprintf(s.env.Out, "- %s: worktree unavailable\n", status.Repo)
				continue
			}
			fmt.Fprintf(s.env.Out, "- %s: %s %s (%s)\n", status.Repo, status.Git.Branch, status.Git.Head, fileStatus(*status.Git))
		}
	}
	return nil
}

func contextBriefPayload(d contextData, index string) map[string]any {
	state := d.State
	assetCounts := map[string]int{}
	for _, asset := range d.Assets.Items {
		assetCounts[asset.Kind]++
	}
	activeDecisions := 0
	for _, decision := range d.Decisions.Items {
		if decision.Status == "active" {
			activeDecisions++
		}
	}
	return map[string]any{
		"initialized": true, "index_markdown": index,
		"title": contextClip(state.Title, 160), "goal": contextClip(state.Goal, 400),
		"stage": contextClip(state.Stage, 80), "focus": contextClip(state.Focus, 400), "updated_at": state.UpdatedAt,
		"asset_counts": assetCounts, "active_decisions_count": activeDecisions, "total_decisions_count": len(d.Decisions.Items),
		"requirements_count": len(state.Requirements), "open_items_count": len(activeContextItems(state.OpenItems)),
		"repos_count": len(state.Repos), "topics_count": len(state.Topics),
	}
}

func (s contextStore) liveRepos() ([]contextLiveRepo, error) {
	rows := []contextLiveRepo{}
	selection, err := contextSafePath(s.root, filepath.Join(".aiw", "change.yaml"))
	if err != nil {
		return nil, err
	}
	if _, err := os.Lstat(selection); os.IsNotExist(err) {
		return rows, nil
	}
	spec, err := loadSpec(s.root, s.cfg)
	if err != nil {
		return nil, err
	}
	slices.Sort(spec.Repos)
	for _, name := range spec.Repos {
		if err := s.env.ctx.Err(); err != nil {
			return nil, err
		}
		row := contextLiveRepo{Repo: name, Missing: true}
		path, err := filepath.EvalSymlinks(filepath.Join(s.root, "repos", name))
		if err == nil {
			if root, err := s.env.gitRoot(path); err == nil && root == path {
				status, err := s.env.gitStatus(path)
				if err != nil {
					return nil, fmt.Errorf("read Git status for repository %s: %w", name, err)
				}
				if err := rejectContextSecrets(name, status.Branch, status.Upstream); err != nil {
					return nil, err
				}
				row.Git, row.Missing = &status, false
			}
		}
		rows = append(rows, row)
	}
	return rows, s.env.ctx.Err()
}
