package aiw

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func (r commandEnv) initProject(target string, skipSkills bool, withContext ...bool) error {
	contextEnabled := len(withContext) > 0 && withContext[0]
	path := r.resolvePath(target)
	if err := os.MkdirAll(path, 0755); err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(path, ".git")); os.IsNotExist(err) {
		entries, err := os.ReadDir(path)
		if err != nil {
			return err
		}
		if len(entries) != 0 {
			return fmt.Errorf("refusing to initialize Git in a nonempty directory: %s", path)
		}
		if _, err := r.git(path, "init", "-b", "main"); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	root, err := r.gitRoot(path)
	if err != nil {
		return fmt.Errorf("inspect Git root at %s: %w", path, err)
	}
	resolvedPath, err := filepath.EvalSymlinks(path)
	if err != nil {
		return fmt.Errorf("resolve Agent Repo path %s: %w", path, err)
	}
	if root != resolvedPath {
		return fmt.Errorf("path must be an Agent Repo root: %s (Git root: %s)", path, root)
	}
	if _, err := os.Stat(filepath.Join(path, "aiw.yaml")); err == nil {
		return fmt.Errorf("aiw.yaml already exists: %s", path)
	}
	if err := checkToolchainPaths(path); err != nil {
		return err
	}
	b, err := r.branch(path)
	if err != nil {
		return err
	}
	cfg := ProjectConfig{Version: 1, Name: filepath.Base(path), Base: b, Repos: map[string]RepoConfig{}}
	cfg.Context.Enabled = contextEnabled
	if err := saveProject(path, cfg); err != nil {
		return err
	}
	if err := syncAgentInstructions(path); err != nil {
		return err
	}
	ignore := filepath.Join(path, ".gitignore")
	old, err := os.ReadFile(ignore)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if !strings.Contains("\n"+string(old)+"\n", "\n/repos/\n") {
		content := string(old)
		if content != "" && !strings.HasSuffix(content, "\n") {
			content += "\n"
		}
		content += "/repos/\n"
		if err := atomicWrite(ignore, []byte(content)); err != nil {
			return err
		}
	}
	if err := writeToolchainFiles(path); err != nil {
		return err
	}
	if err := r.autoSyncVSCodeWorkspace(path, cfg); err != nil {
		return err
	}
	if !skipSkills {
		if err := r.installProjectSkills(path, contextEnabled); err != nil {
			return fmt.Errorf("Agent Repo initialized at %s, but skill installation failed: %w; install skills separately or use your own installer", path, err)
		}
	}
	fmt.Fprintf(r.Out, "initialized %s; edit aiw.yaml, then commit it in the Agent Repo\n", path)
	return nil
}

func (r commandEnv) syncWorkspace() error {
	root, err := projectRoot(r.Cwd)
	if err != nil {
		return err
	}
	actual, err := r.gitRoot(root)
	if err != nil {
		return err
	}
	if actual != root {
		return fmt.Errorf("aiw.yaml must be at the Agent Repo worktree root: %s", root)
	}
	cfg, err := r.loadProject(root)
	if err != nil {
		return err
	}
	if err := r.syncVSCodeWorkspace(root, cfg); err != nil {
		return err
	}
	fmt.Fprintf(r.Out, "synced %s\n", filepath.Join(root, vscodeWorkspaceFile))
	return nil
}
