package aiw

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	agentStart = "<!-- aiw:start -->"
	agentEnd   = "<!-- aiw:end -->"
	agentRules = `## AIW multi-repo Git rules

- The Agent Repo and every business repo have independent Git histories. A commit in one repo does not include changes in another.
- repos/<name> points to an AIW-managed business worktree. The Agent Repo Git status and diff do not show changes inside those worktrees.
- Read aiw.yaml for available repos and .aiw/change.yaml for this Change's selection. Run aiw change materialize after the selection changes and before dispatching business work; check aiw change status --json for readiness.
- Check each business repo's branch, status, diff, tests, and delivery separately (for example, git -C repos/<name> status). Follow that repo's own AGENTS.md and contribution rules.
- Keep commits, pushes, and merge requests in their owning business repos. Record their branch, commit SHA, review link, and verification in the root Change context. Do not treat the root diff as proof of business delivery.
- Inspect local changes before removing a repo or closing a Change. The control plane removes the root worktree only after aiw change close succeeds.`
)

func (r commandEnv) syncAgents() error {
	root, err := projectRoot(r.Cwd)
	if err != nil {
		return err
	}
	if err := syncAgentInstructions(root); err != nil {
		return err
	}
	fmt.Fprintln(r.Out, "updated", filepath.Join(root, "AGENTS.md"))
	return nil
}

func syncAgentInstructions(root string) error {
	path := filepath.Join(root, "AGENTS.md")
	info, err := os.Lstat(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if err == nil && !info.Mode().IsRegular() {
		return fmt.Errorf("refusing to update non-regular AGENTS.md: %s", path)
	}
	var original []byte
	if err == nil {
		original, err = os.ReadFile(path)
		if err != nil {
			return err
		}
	}
	rules := agentRules
	configPath := filepath.Join(root, "aiw.yaml")
	if _, statErr := os.Lstat(configPath); statErr == nil {
		config, readErr := os.ReadFile(configPath)
		if readErr != nil {
			return readErr
		}
		var project ProjectConfig
		if decodeErr := decodeYAML(config, &project); decodeErr != nil {
			return fmt.Errorf("aiw.yaml: %w", decodeErr)
		}
		if project.Context.Enabled {
			rules += "\n\n" + agentContextRules
		}
	} else if !os.IsNotExist(statErr) {
		return statErr
	}
	updated, err := updateAgentBlockWithRules(original, rules)
	if err != nil {
		return fmt.Errorf("AGENTS.md: %w", err)
	}
	if bytes.Equal(original, updated) && info != nil {
		return nil
	}
	return atomicWrite(path, updated)
}

func updateAgentBlock(original []byte) ([]byte, error) {
	return updateAgentBlockWithRules(original, agentRules)
}

const agentContextRules = `## Change Context (opt-in)

- Run aiw context brief or read .aiw/context/index.md at session start when it exists, then recall only the needed repository, topic, decision, requirement, or asset slice. Do not dump the full context directory.
- Silently record meaningful milestones for requirements, external assets, decisions, blockers, and repository implementation or verification in .aiw/context/ with aiw context record.
- Use aiw context record topic for free-form topic slices under .aiw/context/topics/ and register them for later recall.
- For an active Change handoff, use aiw context handoff after recording progress and open items. Verify current state when resuming.
- Before archiving a completed session in any harness, use aiw-archive-session to record ADR decisions and milestones into .aiw/context/, verify with aiw context check, and then soft-archive the session through the harness.
- Keep long-term promotion default-deny. Run aiw context promote-candidates, review its strict candidates, and write durable knowledge to the configured docsDirs only when the evidence qualifies.
- Before closing a Change, run aiw context check and archive it with aiw context archive. Archives are immutable zip files and can be searched without extraction.`

func updateAgentBlockWithRules(original []byte, rules string) ([]byte, error) {
	start := []byte(agentStart)
	end := []byte(agentEnd)
	startCount, endCount := bytes.Count(original, start), bytes.Count(original, end)
	if (startCount == 0 && endCount != 0) || (startCount != 0 && endCount == 0) || startCount > 1 || endCount > 1 {
		return nil, fmt.Errorf("expected exactly one matched aiw:start / aiw:end pair")
	}
	eol := "\n"
	if bytes.Contains(original, []byte("\r\n")) {
		eol = "\r\n"
	}
	inner := eol + strings.ReplaceAll(rules, "\n", eol) + eol
	if startCount == 0 {
		updated := append([]byte(nil), original...)
		if len(updated) > 0 {
			if !bytes.HasSuffix(updated, []byte("\n")) {
				updated = append(updated, eol...)
			}
			updated = append(updated, eol...)
		}
		updated = append(updated, agentStart...)
		updated = append(updated, inner...)
		updated = append(updated, agentEnd...)
		updated = append(updated, eol...)
		return updated, nil
	}
	startAt, endAt := bytes.Index(original, start), bytes.Index(original, end)
	if startAt >= endAt || !standaloneMarker(original, startAt, start) || !standaloneMarker(original, endAt, end) {
		return nil, fmt.Errorf("aiw markers must be ordered and each on its own line")
	}
	updated := make([]byte, 0, len(original)+len(inner))
	updated = append(updated, original[:startAt+len(start)]...)
	updated = append(updated, inner...)
	updated = append(updated, original[endAt:]...)
	return updated, nil
}

func standaloneMarker(data []byte, at int, marker []byte) bool {
	if at > 0 && data[at-1] != '\n' {
		return false
	}
	after := data[at+len(marker):]
	return len(after) == 0 || after[0] == '\n' || bytes.HasPrefix(after, []byte("\r\n"))
}
