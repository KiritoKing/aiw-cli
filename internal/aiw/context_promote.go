package aiw

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

var transientContextTitle = regexp.MustCompile(`(?i)\b(?:mr\s*[!#]?[0-9]+|merge request|pull request|ci (?:run|failure|status)|pipeline|blocked|blocker)\b|流水线|临时阻塞|待解阻塞`)
var transientContextSource = regexp.MustCompile(`(?i)/(?:merge_requests?|pulls?|actions/runs|pipelines?|pipelineRuns?|builds?|developmentTask)(?:/|$)`)

var contextPromotionRedlines = [...]string{
	"只保留下一次 Change 仍适用的事实或生效决策。",
	"MR、CI 流水线、阻塞、单次交付状态和废止决策留在归档。",
	"显式长期标记仍须有依据。跨仓决策须同时提供依据和可复查来源。",
	"未经验证的推断、待确认口径和凭据不得写入常青文档。",
	"只提炼结论、适用范围和依据。由维护者确认后写入 docsDirs。",
}

func (s contextStore) promote() error {
	d, err := s.load()
	if errors.Is(err, errContextUninitialized) {
		return s.emitPromotion([]contextDecision{})
	}
	if err != nil {
		return err
	}
	if problems := validateContextDecisions(d.Decisions.Items); len(problems) > 0 {
		return errors.New(strings.Join(problems, "\n"))
	}
	return s.emitPromotion(contextPromotionCandidates(d.Decisions.Items))
}

func (s contextStore) emitPromotion(candidates []contextDecision) error {
	if err := rejectContextValueSecrets(candidates); err != nil {
		return err
	}
	if s.env.jsonOutput {
		return s.env.writeJSON(map[string]any{"candidates": candidates, "redlines": contextPromotionRedlines})
	}
	fmt.Fprintf(s.env.Out, "Promotion candidates (%d)\n", len(candidates))
	for _, decision := range candidates {
		fmt.Fprintf(s.env.Out, "- %s · %s\n  %s\n  Evidence: %s\n", decision.ID,
			contextLine(decision.Title), contextLine(decision.Decision), contextLine(decision.Rationale))
		for _, source := range decision.SourceURLs {
			fmt.Fprintln(s.env.Out, "  Source:", source)
		}
	}
	fmt.Fprintln(s.env.Out, "\nPromotion redlines")
	for _, line := range contextPromotionRedlines {
		fmt.Fprintln(s.env.Out, "-", line)
	}
	return nil
}

func contextPromotionCandidates(items []contextDecision) []contextDecision {
	out := []contextDecision{}
	for _, item := range items {
		if item.Status != "active" || item.SupersededBy != "" || strings.TrimSpace(item.Rationale) == "" ||
			strings.TrimSpace(item.Decision) == "" || transientContextTitle.MatchString(item.Title+" "+item.Decision) {
			continue
		}
		cross := slices.Contains(item.Scope, "cross-repo") || len(splitContextCSV(strings.Join(item.Scope, ","))) >= 2
		hasSource, transient := false, false
		for _, source := range item.SourceURLs {
			u, err := url.Parse(source)
			if err != nil || u.Host == "" || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") {
				continue
			}
			if transientContextSource.MatchString(u.Path) {
				transient = true
			} else {
				hasSource = true
			}
		}
		if transient && !hasSource {
			continue
		}
		if item.Durability == "long_term" || cross && hasSource {
			out = append(out, item)
		}
	}
	slices.SortFunc(out, func(a, b contextDecision) int { return strings.Compare(a.ID, b.ID) })
	return out
}
