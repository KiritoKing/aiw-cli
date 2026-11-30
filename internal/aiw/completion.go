package aiw

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

func completeDirectory(_ *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
	if len(args) != 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	return nil, cobra.ShellCompDirectiveFilterDirs
}

func registerContextCompletions(root *cobra.Command, runEnv func(*cobra.Command) (commandEnv, error)) {
	var contextCommand *cobra.Command
	for _, command := range root.Commands() {
		if command.Name() == "context" {
			contextCommand = command
			break
		}
	}
	if contextCommand == nil {
		return
	}
	var registerCommand func(*cobra.Command)
	registerCommand = func(command *cobra.Command) {
		register := func(name string, complete cobra.CompletionFunc) {
			if command.Flags().Lookup(name) != nil {
				_ = command.RegisterFlagCompletionFunc(name, complete)
			}
		}
		register("repo", completeContextRepos(runEnv))
		register("name", completeContextRepos(runEnv))
		register("topic", completeContextTopics(runEnv))
		register("slug", completeContextTopics(runEnv))
		register("kind", completeContextKinds())
		register("archive", completeContextArchives(runEnv))
		for _, child := range command.Commands() {
			registerCommand(child)
		}
	}
	registerCommand(contextCommand)
}

func completeContextRepos(runEnv func(*cobra.Command) (commandEnv, error)) cobra.CompletionFunc {
	return func(cmd *cobra.Command, args []string, prefix string) ([]string, cobra.ShellCompDirective) {
		if len(args) != 0 {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		r, err := runEnv(cmd)
		if err != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		root, err := projectRoot(r.Cwd)
		if err != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		cfg, err := r.loadProject(root)
		if err != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		var matches []string
		selected := map[string]bool{}
		for _, name := range repoNames(cfg) {
			selected[name] = true
		}
		if state, ok := readContextStateForCompletion(root); ok {
			for name := range state.Repos {
				selected[name] = true
			}
		}
		for name := range selected {
			if strings.HasPrefix(name, prefix) {
				matches = append(matches, name)
			}
		}
		slices.Sort(matches)
		return matches, cobra.ShellCompDirectiveNoFileComp
	}
}

func completeContextTopics(runEnv func(*cobra.Command) (commandEnv, error)) cobra.CompletionFunc {
	return func(cmd *cobra.Command, args []string, prefix string) ([]string, cobra.ShellCompDirective) {
		if len(args) != 0 {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		r, err := runEnv(cmd)
		if err != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		root, err := projectRoot(r.Cwd)
		if err != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		topicsDir, err := contextSafePath(root, filepath.Join(".aiw", "context", "topics"))
		if err != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		var matches []string
		if state, ok := readContextStateForCompletion(root); ok {
			for slug := range state.Topics {
				path := filepath.Join(topicsDir, slug+".md")
				info, statErr := os.Lstat(path)
				if statErr == nil && info.Mode().IsRegular() && strings.HasPrefix(slug, prefix) {
					matches = append(matches, slug)
				}
			}
		}
		slices.Sort(matches)
		return matches, cobra.ShellCompDirectiveNoFileComp
	}
}

func completeContextArchives(runEnv func(*cobra.Command) (commandEnv, error)) cobra.CompletionFunc {
	return func(cmd *cobra.Command, args []string, prefix string) ([]string, cobra.ShellCompDirective) {
		if len(args) != 0 {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		r, err := runEnv(cmd)
		if err != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		root, err := projectRoot(r.Cwd)
		if err != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		cfg, err := r.loadProject(root)
		if err != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		archiveDir, err := contextSafePath(root, cfg.Context.withDefaults().ArchiveDir)
		if err != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		entries, err := os.ReadDir(archiveDir)
		if err != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		var matches []string
		for _, entry := range entries {
			if !entry.Type().IsRegular() || filepath.Ext(entry.Name()) != ".zip" {
				continue
			}
			name := strings.TrimSuffix(entry.Name(), ".zip")
			if validContextArchiveID(name) && strings.HasPrefix(name, prefix) {
				matches = append(matches, name)
			}
		}
		slices.Sort(matches)
		return matches, cobra.ShellCompDirectiveNoFileComp
	}
}

func completeContextKinds() cobra.CompletionFunc {
	return func(_ *cobra.Command, _ []string, prefix string) ([]string, cobra.ShellCompDirective) {
		const directive = cobra.ShellCompDirectiveNoFileComp
		leading := prefix[:strings.LastIndexByte(prefix, ',')+1]
		partial := strings.TrimPrefix(prefix, leading)
		selected := map[string]bool{}
		for _, item := range strings.Split(strings.TrimSuffix(leading, ","), ",") {
			if item != "" {
				selected[item] = true
			}
		}
		var matches []string
		for _, kind := range contextAssetKinds {
			if !selected[kind] && strings.HasPrefix(kind, partial) {
				matches = append(matches, leading+kind)
			}
		}
		return matches, directive
	}
}

func readContextStateForCompletion(root string) (contextState, bool) {
	path, err := contextSafePath(root, filepath.Join(".aiw", "context", "state.json"))
	if err != nil {
		return contextState{}, false
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return contextState{}, false
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return contextState{}, false
	}
	var state contextState
	if err := decodeContextJSON(raw, &state); err != nil {
		return contextState{}, false
	}
	return state, true
}

var contextArchiveNamePattern = regexp.MustCompile(`^(\d{4})-(\d{2})-([A-Za-z0-9][A-Za-z0-9._-]*)$`)

func validContextArchiveID(value string) bool {
	match := contextArchiveNamePattern.FindStringSubmatch(value)
	if match == nil {
		return false
	}
	month, err := strconv.Atoi(match[2])
	return err == nil && month >= 1 && month <= 12
}

func registerRulesCompletion(cmd *cobra.Command, runEnv func(*cobra.Command) (commandEnv, error)) {
	_ = cmd.MarkFlagDirname("source")
	_ = cmd.RegisterFlagCompletionFunc("output", func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
		return nil, cobra.ShellCompDirectiveDefault
	})
	_ = cmd.RegisterFlagCompletionFunc("placement", completeRuleChoices("head", "tail"))
	_ = cmd.RegisterFlagCompletionFunc("tokenizer", completeRuleChoices("o200k_base", "cl100k_base"))
	_ = cmd.RegisterFlagCompletionFunc("profile", completeRules(runEnv, false))
	_ = cmd.RegisterFlagCompletionFunc("sections", completeRules(runEnv, true))
}

func completeRuleChoices(choices ...string) cobra.CompletionFunc {
	return func(_ *cobra.Command, _ []string, prefix string) ([]string, cobra.ShellCompDirective) {
		var matches []string
		for _, choice := range choices {
			if strings.HasPrefix(choice, prefix) {
				matches = append(matches, choice)
			}
		}
		return matches, cobra.ShellCompDirectiveNoFileComp
	}
}

func completeRules(runEnv func(*cobra.Command) (commandEnv, error), sections bool) cobra.CompletionFunc {
	return func(cmd *cobra.Command, args []string, prefix string) ([]string, cobra.ShellCompDirective) {
		const directive = cobra.ShellCompDirectiveNoFileComp
		if len(args) != 0 {
			return nil, directive
		}
		r, err := runEnv(cmd)
		if err != nil {
			return nil, directive
		}
		source, _ := cmd.Flags().GetString("source")
		cfg, err := loadRulesConfig(r.resolvePath(source))
		if err != nil {
			return nil, directive
		}
		if !sections {
			var matches []string
			for name := range cfg.profiles {
				if strings.HasPrefix(name, prefix) && !strings.ContainsAny(name, "\t\r\n") {
					matches = append(matches, name)
				}
			}
			slices.Sort(matches)
			return matches, directive
		}

		profile, _ := cmd.Flags().GetString("profile")
		order, err := cfg.sectionOrder(rulesFlag(cmd, "profile", profile, cfg.profile))
		if err != nil {
			return nil, directive
		}
		leading := prefix[:strings.LastIndexByte(prefix, ',')+1]
		var matches []string
		if leading == "" && strings.HasPrefix("*", prefix) {
			matches = append(matches, "*")
		}
		selected := make(map[string]bool)
		if leading != "" {
			for _, id := range strings.Split(strings.TrimSuffix(leading, ","), ",") {
				id = trimRuleSpace(id)
				if selected[id] || !slices.Contains(order, id) {
					return nil, directive
				}
				selected[id] = true
			}
		}
		partial := strings.TrimLeftFunc(strings.TrimPrefix(prefix, leading), isRuleSpace)
		leading = prefix[:len(prefix)-len(partial)]
		for _, id := range order {
			if !selected[id] && strings.HasPrefix(id, partial) {
				matches = append(matches, leading+id)
			}
		}
		return matches, directive
	}
}

func completeRepos(runEnv func(*cobra.Command) (commandEnv, error)) cobra.CompletionFunc {
	return func(cmd *cobra.Command, args []string, prefix string) ([]string, cobra.ShellCompDirective) {
		var matches []string
		if len(args) != 0 {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		r, err := runEnv(cmd)
		if err != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		root, err := projectRoot(r.Cwd)
		if err != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		cfg, err := r.loadProject(root)
		if err != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		selected, _ := cmd.Flags().GetStringArray("repo")
		for _, name := range repoNames(cfg) {
			if !strings.HasPrefix(name, prefix) || slices.Contains(selected, name) {
				continue
			}
			repo := cfg.Repos[name]
			detail := "base " + repo.Base
			if description := repoDescription(repo.Metadata); description != "" {
				detail += " · " + terminalLabel(description)
			}
			matches = append(matches, cobra.CompletionWithDesc(name, detail))
		}
		return matches, cobra.ShellCompDirectiveNoFileComp
	}
}

func completeBranches(runEnv func(*cobra.Command) (commandEnv, error)) cobra.CompletionFunc {
	return func(cmd *cobra.Command, args []string, prefix string) ([]string, cobra.ShellCompDirective) {
		if len(args) != 0 {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		r, err := runEnv(cmd)
		if err != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		home, project, err := r.changeIndex()
		if err != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		states, err := listChangeStates(home, project)
		if err != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		var matches []string
		for _, state := range states {
			if strings.HasPrefix(state.Branch, prefix) {
				matches = append(matches, cobra.CompletionWithDesc(state.Branch, state.Phase))
			}
		}
		return matches, cobra.ShellCompDirectiveNoFileComp
	}
}

func repoDescription(metadata map[string]any) string {
	description, _ := metadata["description"].(string)
	return strings.Join(strings.Fields(description), " ")
}
