package aiw

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
)

type ChangeContext struct {
	commandEnv
	Root    string
	Project string
	Branch  string
	Config  ProjectConfig
	Home    string
}

func (r commandEnv) currentChange() (ChangeContext, error) {
	root, err := projectRoot(r.Cwd)
	if err != nil {
		return ChangeContext{}, err
	}
	actual, err := r.gitRoot(root)
	if err != nil || actual != root {
		return ChangeContext{}, fmt.Errorf("aiw.yaml must be at the Agent Repo worktree root: %s", root)
	}
	cfg, err := r.loadProject(root)
	if err != nil {
		return ChangeContext{}, err
	}
	b, err := r.branch(root)
	if err != nil {
		return ChangeContext{}, err
	}
	if b == cfg.Base {
		return ChangeContext{}, fmt.Errorf("run this command in a control-plane-created Change worktree, not the Agent Repo base branch %s", b)
	}
	if err := r.assertBranchName(b); err != nil {
		return ChangeContext{}, err
	}
	common, err := r.gitCommonDir(root)
	if err != nil {
		return ChangeContext{}, err
	}
	home, err := r.dataHome()
	if err != nil {
		return ChangeContext{}, err
	}
	return ChangeContext{commandEnv: r, Root: root, Project: common, Branch: b, Config: cfg, Home: home}, nil
}

func (c ChangeContext) worktreePath(name string) string {
	return filepath.Join(c.Home, "repo-worktrees", hash(c.Project), hash(c.Branch), name)
}

func (c ChangeContext) linkPath(name string) string {
	return filepath.Join(c.Root, "repos", name)
}

func (c ChangeContext) state() (ChangeState, error) {
	s, err := loadState(c.Home, c.Project, c.Branch)
	if err != nil {
		return s, err
	}
	if s.Project != "" && (s.Project != c.Project || s.Branch != c.Branch) {
		return s, fmt.Errorf("change state identity mismatch")
	}
	if s.Project == "" {
		s = ChangeState{Project: c.Project, Root: c.Root, Branch: c.Branch, Repos: map[string]RepoState{}, Phase: "new"}
	} else if s.Root != c.Root {
		if _, err := os.Stat(s.Root); err == nil {
			return s, fmt.Errorf("branch %s is already registered at %s", c.Branch, s.Root)
		}
		s.Root = c.Root
	}
	return s, nil
}

func (c ChangeContext) materialize(discard bool) error {
	return c.reconcile(discard, true)
}

func (c ChangeContext) reconcile(discard, runLifecycle bool) error {
	spec, err := loadSpec(c.Root, c.Config)
	if err != nil {
		return err
	}
	tracked, err := c.git(c.Root, "ls-files", "--", "repos")
	if err != nil {
		return err
	}
	if tracked != "" {
		return fmt.Errorf("repos/ contains tracked Agent Repo files; remove them from Git before materializing")
	}
	for _, name := range spec.Repos {
		if !c.gitOk(c.Root, "check-ignore", "--quiet", "--no-index", "repos/"+name) {
			return fmt.Errorf("repos/%s is not ignored by the Agent Repo; add /repos/ to .gitignore", name)
		}
	}
	registry, err := loadRegistry(c.Home)
	if err != nil {
		return err
	}
	s, err := c.state()
	if err != nil {
		return err
	}
	desired := map[string]bool{}
	for _, name := range spec.Repos {
		desired[name] = true
	}
	removed := []string{}
	for name, old := range s.Repos {
		if !desired[name] && old.Path != "" {
			removed = append(removed, name)
		}
	}
	sort.Strings(removed)
	stores := map[string]string{}
	for _, name := range spec.Repos {
		store, err := c.storeFor(c.Config, registry, name)
		if err != nil {
			return err
		}
		stores[name] = store
		if _, exists := s.Repos[name]; !exists {
			if _, err := os.Lstat(c.worktreePath(name)); err == nil {
				return fmt.Errorf("unregistered worktree path exists: %s", c.worktreePath(name))
			} else if !os.IsNotExist(err) {
				return err
			}
			if _, err := os.Lstat(c.linkPath(name)); err == nil {
				return fmt.Errorf("unregistered link exists: %s", c.linkPath(name))
			} else if !os.IsNotExist(err) {
				return err
			}
			if c.gitOk(store, "show-ref", "--verify", "--quiet", "refs/heads/"+c.Branch) && s.Phase != "closed" {
				return fmt.Errorf("branch %s already exists in repo %s; use change repair if this is an interrupted AIW operation", c.Branch, name)
			}
		}
	}
	removedStores := map[string]string{}
	if runLifecycle {
		for _, name := range removed {
			old := s.Repos[name]
			store, err := c.stateStore(name, old)
			if err != nil {
				return err
			}
			removedStores[name] = store
			if err := c.checkOwned(name, old.Path, store); err != nil {
				return err
			}
			dirty, err := c.dirtyDetails(old.Path)
			if err != nil {
				return err
			}
			if dirty != "" && !discard {
				return fmt.Errorf("repo %s has local changes; inspect %s or run aiw change cleanup %s explicitly before removing it from the Change", name, old.Path, name)
			}
		}
	}
	if err := c.autoSyncVSCodeWorkspace(c.Root, c.Config); err != nil {
		return err
	}
	s.Phase = "materializing"
	if err := saveState(c.Home, s); err != nil {
		return err
	}
	for _, name := range spec.Repos {
		if old, exists := s.Repos[name]; exists && old.Path != "" {
			if err := c.checkOwned(name, old.Path, stores[name]); err != nil {
				return err
			}
			old.Store = stores[name]
			old.recordCleanup(c.Config.Repos[name].Cleanup)
			s.Repos[name] = old
			continue
		}
		path := c.worktreePath(name)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			return err
		}
		baseRef := "refs/remotes/origin/" + c.Config.Repos[name].Base
		existingBranch := c.gitOk(stores[name], "show-ref", "--verify", "--quiet", "refs/heads/"+c.Branch)
		base := s.Repos[name].Base
		if base == "" || !existingBranch {
			base, err = c.refSHA(stores[name], baseRef)
			if err != nil {
				return fmt.Errorf("repo %s has no local baseline; run aiw repo sync %s: %w", name, name, err)
			}
		}
		args := []string{"worktree", "add", "-b", c.Branch, path, base}
		if existingBranch {
			if s.Phase != "materializing" || s.Repos[name].Base == "" {
				return fmt.Errorf("unowned branch %s in repo %s", c.Branch, name)
			}
			args = []string{"worktree", "add", path, c.Branch}
		}
		if _, err := c.git(stores[name], args...); err != nil {
			return err
		}
		entry := RepoState{Path: path, Base: base, Store: stores[name], Setup: "pending"}
		entry.recordCleanup(c.Config.Repos[name].Cleanup)
		s.Repos[name] = entry
		if err := saveState(c.Home, s); err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(c.linkPath(name)), 0755); err != nil {
			return err
		}
		if err := os.Symlink(path, c.linkPath(name)); err != nil {
			return err
		}
		fmt.Fprintf(c.Out, "materialized %s -> %s\n", name, path)
	}
	if runLifecycle {
		for _, name := range removed {
			if err := c.cleanupRepo(&s, name, false); err != nil {
				return err
			}
			entry := s.Repos[name]
			if err := c.removeWorktree(name, entry.Path, removedStores[name], discard); err != nil {
				return err
			}
			entry.Path = ""
			s.Repos[name] = entry
			if err := saveState(c.Home, s); err != nil {
				return err
			}
		}
	}
	if !runLifecycle {
		for _, name := range spec.Repos {
			entry := s.Repos[name]
			repo := c.Config.Repos[name]
			if repo.Setup == nil && entry.Setup == "" {
				entry.Setup = "success"
				s.Repos[name] = entry
			}
		}
		s.Phase = "setup-pending"
		if selectionReady(spec.Repos, s) {
			s.Phase = "ready"
		}
		return saveState(c.Home, s)
	}
	s.Phase = "setup-pending"
	if err := saveState(c.Home, s); err != nil {
		return err
	}
	names := append([]string(nil), spec.Repos...)
	sort.Strings(names)
	for _, name := range names {
		if s.Repos[name].Setup == "running" {
			return fmt.Errorf("repo %s setup was interrupted; run aiw change setup %s to retry explicitly", name, name)
		}
	}
	for _, name := range names {
		entry := s.Repos[name]
		if entry.Setup == "success" {
			entry.Setup = "pending"
		}
		entry.CleanupStatus = ""
		s.Repos[name] = entry
		if err := saveState(c.Home, s); err != nil {
			return err
		}
		if err := c.setupRepo(&s, name); err != nil {
			return err
		}
	}
	s.Phase = "ready"
	if err := saveState(c.Home, s); err != nil {
		return err
	}
	return nil
}

func (c ChangeContext) checkOwned(name, path, store string) error {
	if !safeKey.MatchString(name) {
		return fmt.Errorf("invalid repository name in Change state: %q", name)
	}
	if path != c.worktreePath(name) {
		return fmt.Errorf("worktree path mismatch for %s: %s", name, path)
	}
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("managed worktree path is not a directory: %s", path)
	}
	actual, err := c.gitCommonDir(path)
	if err != nil {
		return err
	}
	storeReal, err := filepath.EvalSymlinks(store)
	if err != nil || actual != storeReal {
		return fmt.Errorf("worktree %s is not owned by managed store %s", path, store)
	}
	b, err := c.branch(path)
	if err != nil || b != c.Branch {
		return fmt.Errorf("worktree %s is not on expected branch %s", path, c.Branch)
	}
	link, err := os.Readlink(c.linkPath(name))
	if err != nil {
		if os.IsNotExist(err) {
			if err := os.MkdirAll(filepath.Dir(c.linkPath(name)), 0755); err != nil {
				return err
			}
			return os.Symlink(path, c.linkPath(name))
		}
		return err
	}
	if link != path {
		return fmt.Errorf("link %s points outside registered worktree", c.linkPath(name))
	}
	return nil
}

func (c ChangeContext) removeWorktree(name, path, store string, discard bool) error {
	if err := c.checkOwned(name, path, store); err != nil {
		return err
	}
	details, err := c.dirtyDetails(path)
	if err != nil {
		return err
	}
	if details != "" && !discard {
		return fmt.Errorf("repo %s has local changes; inspect %s or explicitly pass --discard-changes", name, path)
	}
	args := []string{"worktree", "remove"}
	if details != "" {
		args = append(args, "--force")
	}
	args = append(args, path)
	if _, err := c.git(store, args...); err != nil {
		return err
	}
	if err := os.Remove(c.linkPath(name)); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

type StatusRow struct {
	Repo    string    `json:"repo"`
	Path    string    `json:"path"`
	State   GitStatus `json:"git"`
	BaseSHA string    `json:"baseSha,omitempty"`
	Drift   bool      `json:"drift"`
	Active  bool      `json:"active"`
	Phase   string    `json:"phase,omitempty"`
	Ready   bool      `json:"ready"`
	Setup   string    `json:"setup,omitempty"`
	Cleanup string    `json:"cleanup,omitempty"`
}

func (c ChangeContext) statusRows() ([]StatusRow, error) {
	s, err := c.state()
	if err != nil {
		return nil, err
	}
	rootStatus, err := c.gitStatus(c.Root)
	if err != nil {
		return nil, err
	}
	ready := s.Phase == "ready"
	if ready {
		spec, err := loadSpec(c.Root, c.Config)
		ready = err == nil && selectionReady(spec.Repos, s)
	}
	rows := []StatusRow{{Repo: "agent-repo", Path: c.Root, State: rootStatus, Drift: rootStatus.Branch != c.Branch, Active: true, Phase: s.Phase, Ready: ready}}
	names := make([]string, 0, len(s.Repos))
	for name := range s.Repos {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		p := s.Repos[name].Path
		if p == "" {
			continue
		}
		gitState, err := c.gitStatus(p)
		if err != nil {
			return nil, fmt.Errorf("repo %s: %w", name, err)
		}
		setup := s.Repos[name].Setup
		if repo, declared := c.Config.Repos[name]; setup == "" && declared && repo.Setup == nil {
			setup = "success"
		}
		rows = append(rows, StatusRow{Repo: name, Path: p, State: gitState, BaseSHA: s.Repos[name].Base, Drift: gitState.Branch != c.Branch, Active: true, Ready: setup == "success", Setup: setup, Cleanup: s.Repos[name].CleanupStatus})
	}
	return rows, nil
}

func (c ChangeContext) status() error {
	rows, err := c.statusRows()
	if err != nil {
		return err
	}
	if c.jsonOutput {
		return c.writeJSON(rows)
	}
	rootLabel := fileStatus(rows[0].State)
	if rows[0].Drift {
		rootLabel += ", drift"
	}
	fmt.Fprintf(c.Out, "Change %s  Phase: %s  Ready: %t\n", c.Branch, rows[0].Phase, rows[0].Ready)
	fmt.Fprintf(c.Out, "Agent Repo  %s  %s\n", rootLabel, terminalLabel(c.Root))
	cells := make([][]string, 0, len(rows)-1)
	for _, row := range rows[1:] {
		drift := "—"
		if row.Drift {
			drift = "drift"
		}
		cells = append(cells, []string{row.Repo, row.State.Branch, fileStatus(row.State), drift, row.Setup, row.Cleanup, row.Path})
	}
	if len(cells) == 0 {
		return nil
	}
	return c.printTable([]string{"REPO", "BRANCH", "FILES", "DRIFT", "SETUP", "CLEANUP", "PATH"}, cells, 2, 3, 4, 5)
}

func fileStatus(state GitStatus) string {
	if !state.Dirty {
		return "clean"
	}
	return fmt.Sprintf("dirty (%d)", state.Changed)
}

func (c ChangeContext) updateSelection(action, name string) error {
	if _, ok := c.Config.Repos[name]; !ok && action == "add" {
		return fmt.Errorf("unknown repo %s", name)
	}
	spec := ChangeSpec{Version: 1}
	if _, err := os.Stat(specPath(c.Root)); err == nil {
		var loadErr error
		spec, loadErr = readSpec(c.Root)
		if loadErr != nil {
			return loadErr
		}
	}
	selected := map[string]bool{}
	for _, existing := range spec.Repos {
		selected[existing] = true
	}
	if action == "add" {
		selected[name] = true
	} else {
		if _, declared := c.Config.Repos[name]; !declared && !selected[name] {
			return fmt.Errorf("unknown repo %s", name)
		}
		delete(selected, name)
	}
	if len(selected) == 0 {
		return fmt.Errorf("change must select at least one repo")
	}
	spec.Repos = spec.Repos[:0]
	for item := range selected {
		spec.Repos = append(spec.Repos, item)
	}
	sort.Strings(spec.Repos)
	if err := c.selectRepos(spec.Repos); err != nil {
		return err
	}
	s, err := c.state()
	if err != nil {
		return err
	}
	if s.Phase == "ready" {
		return c.materialize(false)
	}
	return nil
}

func (c ChangeContext) selectRepos(names []string) error {
	if len(names) == 0 {
		return fmt.Errorf("at least one repo is required")
	}
	seen := map[string]bool{}
	for _, name := range names {
		if _, ok := c.Config.Repos[name]; !ok {
			return fmt.Errorf("unknown repo %s", name)
		}
		if seen[name] {
			return fmt.Errorf("duplicate repo %s", name)
		}
		seen[name] = true
	}
	sort.Strings(names)
	previous, _ := os.ReadFile(specPath(c.Root))
	if err := saveSpec(c.Root, ChangeSpec{Version: 1, Repos: names}); err != nil {
		return err
	}
	current, err := os.ReadFile(specPath(c.Root))
	if err != nil {
		return err
	}
	if string(previous) == string(current) {
		return nil
	}
	if _, err := c.git(c.Root, "add", "--", ".aiw/change.yaml"); err != nil {
		return err
	}
	if _, err := c.git(c.Root, "commit", "-m", "aiw: update repository selection", "--only", "--", ".aiw/change.yaml"); err != nil {
		return err
	}
	return nil
}

func (c ChangeContext) repair() error {
	s, err := c.state()
	if err != nil {
		return err
	}
	if s.Phase == "closing" {
		for name, entry := range s.Repos {
			if entry.Path != "" {
				if _, err := os.Stat(entry.Path); os.IsNotExist(err) {
					_ = os.Remove(c.linkPath(name))
					entry.Path = ""
					s.Repos[name] = entry
				}
			}
		}
		return saveState(c.Home, s)
	}
	spec, err := loadSpec(c.Root, c.Config)
	if err != nil {
		return err
	}
	registry, err := loadRegistry(c.Home)
	if err != nil {
		return err
	}
	for _, name := range spec.Repos {
		if old, ok := s.Repos[name]; ok && old.Path != "" {
			continue
		}
		path := c.worktreePath(name)
		if _, err := os.Stat(path); os.IsNotExist(err) {
			continue
		}
		store, err := c.storeFor(c.Config, registry, name)
		if err != nil {
			return err
		}
		actual, err := c.gitCommonDir(path)
		if err != nil {
			return err
		}
		storeReal, err := filepath.EvalSymlinks(store)
		if err != nil || actual != storeReal {
			return fmt.Errorf("cannot adopt worktree %s: store mismatch", path)
		}
		b, err := c.branch(path)
		if err != nil || b != c.Branch {
			return fmt.Errorf("cannot adopt worktree %s: branch mismatch", path)
		}
		base := s.Repos[name].Base
		if base == "" {
			base, _ = c.refSHA(store, "refs/remotes/origin/"+c.Config.Repos[name].Base)
		}
		s.Repos[name] = RepoState{Path: path, Base: base, Store: store}
		if err := saveState(c.Home, s); err != nil {
			return err
		}
	}
	desired := map[string]bool{}
	for _, name := range spec.Repos {
		desired[name] = true
	}
	for name, entry := range s.Repos {
		if desired[name] || entry.Path == "" {
			continue
		}
		if _, err := os.Lstat(entry.Path); os.IsNotExist(err) {
			_ = os.Remove(c.linkPath(name))
			entry.Path = ""
			s.Repos[name] = entry
			if err := saveState(c.Home, s); err != nil {
				return err
			}
		}
	}
	return c.reconcile(false, false)
}
