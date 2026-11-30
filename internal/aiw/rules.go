package aiw

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"github.com/spf13/cobra"
	"github.com/tiktoken-go/tokenizer"
)

const (
	ruleStart = "<managed-section-start:"
	ruleEnd   = "</managed-section-end:"
)

var (
	errRulesDrift = errors.New("rules snapshot has drift")
	ruleID        = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
	ruleMarker    = regexp.MustCompile(`(<managed-section-start:|</managed-section-end:)([a-z][a-z0-9-]*>)?`)
)

type rulesOptions struct {
	source, profile, sections, output, placement, maxTokens, tokenizer string
	fix                                                                bool
}

type rulesResult struct {
	Status         string   `json:"status"`
	Profile        string   `json:"profile"`
	Sections       []string `json:"sections"`
	Placement      string   `json:"placement"`
	Output         string   `json:"output"`
	ResolvedOutput string   `json:"resolvedOutput"`
	Tokenizer      string   `json:"tokenizer"`
	Tokens         int      `json:"tokens"`
	MaxTokens      int64    `json:"maxTokens"`
	Drift          bool     `json:"drift"`
	Updated        bool     `json:"updated"`
}

func newRulesCommand(runEnv func(*cobra.Command) (commandEnv, error)) *cobra.Command {
	group := commandGroup("rules", "Generate and check modular AGENTS.md snapshots")
	for _, verb := range []struct{ name, description string }{
		{"generate", "Generate or update a rules snapshot"},
		{"check", "Check drift and token budget for a rules snapshot"},
	} {
		var options rulesOptions
		cmd := leaf(verb.name, verb.description, cobra.NoArgs, func(cmd *cobra.Command, _ []string) error {
			r, err := runEnv(cmd)
			if err != nil {
				return err
			}
			return r.runRules(cmd, options)
		})
		flags := cmd.Flags()
		flags.StringVar(&options.source, "source", ".", "repository root or directory containing config.yaml")
		flags.StringVar(&options.profile, "profile", "", "profile name (default from config.yaml)")
		flags.StringVar(&options.sections, "sections", "", "comma-separated sections within the selected profile or *")
		flags.StringVarP(&options.output, "output", "o", "./AGENTS.md", "snapshot path relative to the working directory")
		flags.StringVar(&options.placement, "placement", "", "where to insert new blocks: head or tail (default from config.yaml)")
		flags.StringVar(&options.maxTokens, "max-tokens", "", "positive token budget (default from config.yaml)")
		flags.StringVar(&options.tokenizer, "tokenizer", "", "offline encoding: o200k_base or cl100k_base (default from config.yaml)")
		if verb.name == "check" {
			flags.BoolVar(&options.fix, "fix", false, "write the snapshot if it has drift")
		}
		jsonFlag(cmd)
		registerRulesCompletion(cmd, runEnv)
		group.AddCommand(cmd)
	}
	return group
}

func rulesFlag(cmd *cobra.Command, name, value, fallback string) string {
	if cmd.Flags().Changed(name) {
		return value
	}
	return fallback
}

func (r commandEnv) runRules(cmd *cobra.Command, options rulesOptions) error {
	cfg, err := loadRulesConfig(r.resolvePath(options.source))
	if err != nil {
		return err
	}
	profile := rulesFlag(cmd, "profile", options.profile, cfg.profile)
	placement := rulesFlag(cmd, "placement", options.placement, cfg.placement)
	if placement != "head" && placement != "tail" {
		return fmt.Errorf("placement must be head or tail")
	}
	maxTokens, err := parseRuleBudget(rulesFlag(cmd, "max-tokens", options.maxTokens, cfg.maxTokens))
	if err != nil {
		return err
	}
	encoding := rulesFlag(cmd, "tokenizer", options.tokenizer, cfg.tokenizer)
	if encoding != string(tokenizer.O200kBase) && encoding != string(tokenizer.Cl100kBase) {
		return fmt.Errorf("unsupported tokenizer: %q", encoding)
	}

	order, err := cfg.sectionOrder(profile)
	if err != nil {
		return err
	}
	if cmd.Flags().Changed("sections") {
		order, err = filterRuleSections(order, options.sections, profile)
		if err != nil {
			return err
		}
	}
	blocks, err := cfg.readBlocks(order)
	if err != nil {
		return err
	}
	state, err := readRulesOutput(r.resolvePath(options.output))
	if err != nil {
		return err
	}
	if err := cfg.protectSources(state); err != nil {
		return err
	}
	rendered, err := composeRulesSnapshot(state.text, blocks, placement)
	if err != nil {
		return err
	}
	tokens, err := countRulesTokens(rendered, encoding)
	if err != nil {
		return err
	}
	if int64(tokens) > maxTokens {
		return fmt.Errorf("token budget exceeded: %d > %d (%s), including unmanaged text", tokens, maxTokens, encoding)
	}
	result := rulesResult{
		Status: "ok", Profile: profile, Sections: order, Placement: placement,
		Output: state.requested, ResolvedOutput: state.target, Tokenizer: encoding,
		Tokens: tokens, MaxTokens: maxTokens, Drift: state.info == nil || state.text != rendered,
	}
	if result.Drift {
		if cmd.Name() == "generate" || options.fix {
			if err := state.write(rendered); err != nil {
				return err
			}
			result.Updated = true
		} else {
			result.Status = "drift"
		}
	}
	if r.jsonOutput {
		err = json.NewEncoder(r.Out).Encode(result)
	} else {
		status := result.Status
		if result.Updated {
			status = "updated"
		}
		_, err = fmt.Fprintf(r.Out, "%s: %q (%s, %d/%d tokens, %s)\n",
			status, result.Output, result.Profile, result.Tokens, result.MaxTokens, result.Tokenizer)
	}
	if err != nil {
		return err
	}
	if result.Status == "drift" {
		return errRulesDrift
	}
	return nil
}

func filterRuleSections(order []string, value, profile string) ([]string, error) {
	ids := strings.Split(value, ",")
	for i, id := range ids {
		ids[i] = trimRuleSpace(id)
	}
	if len(ids) == 1 && ids[0] == "*" {
		return order, nil
	}
	selected := make(map[string]bool, len(ids))
	for _, id := range ids {
		if !ruleID.MatchString(id) {
			return nil, fmt.Errorf("invalid section in --sections: %q", id)
		}
		if selected[id] {
			return nil, fmt.Errorf("duplicate section in --sections: %q", id)
		}
		selected[id] = true
	}
	filtered := make([]string, 0, len(ids))
	for _, id := range order {
		if selected[id] {
			filtered = append(filtered, id)
			delete(selected, id)
		}
	}
	for _, id := range ids {
		if selected[id] {
			return nil, fmt.Errorf("section %q is outside profile %q", id, profile)
		}
	}
	return filtered, nil
}

func (cfg rulesConfig) readBlocks(order []string) ([]string, error) {
	blocks := make([]string, 0, len(order))
	for _, id := range order {
		path := filepath.Join(cfg.dir, "sections", id+".md")
		info, err := readRulesInfo(path)
		if err != nil {
			return nil, err
		}
		body, err := readRulesText(path, info)
		if err != nil {
			return nil, err
		}
		body = strings.TrimRightFunc(strings.ReplaceAll(body, "\r\n", "\n"), isRuleSpace)
		if body == "" {
			return nil, fmt.Errorf("empty section: %s", id)
		}
		if ruleMarker.MatchString(body) {
			return nil, fmt.Errorf("reserved managed markers in section body: %s", id)
		}
		blocks = append(blocks, ruleStart+id+">\n"+body+"\n"+ruleEnd+id+">")
	}
	return blocks, nil
}

func isRuleSpace(r rune) bool { return unicode.IsSpace(r) || r == '\uFEFF' }

func trimRuleSpace(s string) string { return strings.TrimFunc(s, isRuleSpace) }

type managedRuleSpan struct {
	start, end int
}

func parseManagedRules(text string) ([]managedRuleSpan, error) {
	var spans []managedRuleSpan
	seen := make(map[string]bool)
	var openID string
	var start int
	for _, match := range ruleMarker.FindAllStringSubmatchIndex(text, -1) {
		if match[4] < 0 {
			return nil, fmt.Errorf("malformed managed marker at byte %d", match[0])
		}
		id := text[match[4] : match[5]-1]
		if text[match[2]:match[3]] == ruleStart {
			if openID != "" {
				return nil, fmt.Errorf("nested managed sections: %s, %s", openID, id)
			}
			if seen[id] {
				return nil, fmt.Errorf("duplicate managed section: %s", id)
			}
			openID, start, seen[id] = id, match[0], true
			continue
		}
		if openID != id {
			return nil, fmt.Errorf("mismatched managed end: %s", id)
		}
		spans = append(spans, managedRuleSpan{start: start, end: match[1]})
		openID = ""
	}
	if openID != "" {
		return nil, fmt.Errorf("unclosed managed section: %s", openID)
	}
	return spans, nil
}

func composeRulesSnapshot(existing string, blocks []string, placement string) (string, error) {
	spans, err := parseManagedRules(existing)
	if err != nil {
		return "", err
	}
	added := max(0, len(blocks)-len(spans))
	offset := 0
	if placement == "head" {
		offset = added
	}

	var rendered strings.Builder
	previous := 0
	for i, span := range spans {
		rendered.WriteString(existing[previous:span.start])
		if i+offset < len(blocks) {
			rendered.WriteString(blocks[i+offset])
		}
		previous = span.end
	}
	rendered.WriteString(existing[previous:])
	text := rendered.String()
	if added > 0 {
		if placement == "head" {
			fragment := strings.Join(blocks[:added], "\n\n")
			rest, bom := strings.CutPrefix(text, "\uFEFF")
			prefix := ""
			if bom {
				prefix = "\uFEFF"
			}
			text = prefix + fragment + "\n"
			if rest != "" {
				text += "\n" + rest
			}
		} else {
			if text != "" && !strings.HasSuffix(text, "\n\n") {
				if !strings.HasSuffix(text, "\n") {
					text += "\n"
				}
				text += "\n"
			}
			text += strings.Join(blocks[len(spans):], "\n\n") + "\n"
		}
	}
	// Removing a slot can join two unmanaged fragments into a new marker.
	actual, err := parseManagedRules(text)
	if err != nil {
		return "", err
	}
	if len(actual) != len(blocks) {
		return "", fmt.Errorf("invalid rendered managed section count")
	}
	for i, span := range actual {
		if text[span.start:span.end] != blocks[i] {
			return "", fmt.Errorf("invalid rendered managed section order")
		}
	}
	return text, nil
}

func countRulesTokens(text, encoding string) (int, error) {
	// The reference encoder rejects its reserved tokens in ordinary text.
	special := []string{"<|endoftext|>", "<|endofprompt|>"}
	if encoding == string(tokenizer.Cl100kBase) {
		special = append(special, "<|fim_prefix|>", "<|fim_middle|>", "<|fim_suffix|>")
	}
	for _, token := range special {
		if strings.Contains(text, token) {
			return 0, fmt.Errorf("text contains a disallowed special token: %s", token)
		}
	}
	codec, err := tokenizer.Get(tokenizer.Encoding(encoding))
	if err != nil {
		return 0, err
	}
	tokens, _, err := codec.Encode(text)
	return len(tokens), err
}
