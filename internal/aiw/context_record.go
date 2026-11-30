package aiw

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

type contextFields map[string]string

func (f contextFields) assign(key string, value *string) {
	if v, ok := f[key]; ok {
		*value = v
	}
}

func (f contextFields) checkSecrets() error {
	for _, key := range sortedContextKeys(f) {
		if !utf8.ValidString(f[key]) {
			return fmt.Errorf("--%s must be valid UTF-8", key)
		}
		if err := rejectContextSecrets(f[key]); err != nil {
			return fmt.Errorf("--%s: %w", key, err)
		}
	}
	return nil
}

func applyContextMeta(state *contextState, fields contextFields) {
	fields.assign("title", &state.Title)
	fields.assign("goal", &state.Goal)
	fields.assign("stage", &state.Stage)
	fields.assign("focus", &state.Focus)
}

type contextRecording struct {
	data  contextData
	files map[string][]byte
	event contextEvent
	date  string
}

func (s contextStore) record(kind string, fields contextFields) error {
	if err := fields.checkSecrets(); err != nil {
		return err
	}
	if err := s.scanWritableContext(); err != nil {
		return err
	}
	now := time.Now()
	d, err := s.load()
	created := false
	if errors.Is(err, os.ErrNotExist) {
		p, pathErr := s.path("state.json")
		if pathErr != nil {
			return pathErr
		}
		if _, statErr := os.Lstat(p); os.IsNotExist(statErr) {
			d, err = s.initialContextData()
			created = err == nil
		}
	}
	if err != nil {
		return err
	}
	rec := contextRecording{
		data: d, files: map[string][]byte{}, date: now.Format(time.DateOnly),
		event: contextEvent{
			TS: now.Format(time.RFC3339), Kind: strings.ReplaceAll(kind, "-", "_"),
			Actor: fields["actor"], Harness: fields["harness"],
		},
	}
	var collection string
	switch kind {
	case "meta":
		applyContextMeta(&rec.data.State, fields)
		rec.event.Ref = contextFallback(rec.data.State.Stage, "general")
		rec.event.Summary = contextFallback(rec.data.State.Focus, rec.data.State.Title)
	case "requirement":
		rec.data.State.Requirements, rec.event.Ref, rec.event.Summary = upsertContextItem(
			rec.data.State.Requirements, fields, "REQ", "in_progress", rec.event.TS)
	case "open-item":
		rec.data.State.OpenItems, rec.event.Ref, rec.event.Summary = upsertContextItem(
			rec.data.State.OpenItems, fields, "BLK", "open", rec.event.TS)
	case "asset":
		collection = "assets.json"
		err = rec.asset(fields)
	case "decision":
		collection = "decisions.json"
		err = rec.decision(fields)
	case "repo":
		err = s.recordRepo(&rec, fields)
	case "topic":
		err = s.recordTopic(&rec, fields)
	case "note":
		rec.event.Ref = contextFallback(fields["ref"], "general")
		rec.event.Summary = fields["summary"]
		if strings.TrimSpace(rec.event.Summary) == "" {
			err = errors.New("--summary is required")
		}
	default:
		err = errors.New("invalid record type")
	}
	if err != nil {
		return err
	}
	if problems := validateContextData(rec.data); len(problems) != 0 {
		return errors.New(strings.Join(problems, "\n"))
	}
	rec.data.State.UpdatedAt = rec.event.TS
	if err := putContextJSON(rec.files, "state.json", rec.data.State); err != nil {
		return err
	}
	if created || collection == "assets.json" {
		if err := putContextJSON(rec.files, "assets.json", rec.data.Assets); err != nil {
			return err
		}
	}
	if created || collection == "decisions.json" {
		if err := putContextJSON(rec.files, "decisions.json", rec.data.Decisions); err != nil {
			return err
		}
	}
	if err := s.appendContextEvent(&rec, created); err != nil {
		return err
	}
	s.renderInto(rec.data, rec.files)
	if err := s.createDirs(); err != nil {
		return err
	}
	if err := s.writeFiles(rec.files); err != nil {
		return err
	}
	return s.result("recorded "+kind, rec.files["index.md"], map[string]any{"ref": rec.event.Ref})
}

func (s contextStore) appendContextEvent(rec *contextRecording, created bool) error {
	raw, err := s.read("timeline.jsonl")
	if err == nil {
		if _, err := parseContextTimeline(raw); err != nil {
			return err
		}
	} else if !created || !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if len(raw) > 0 && !bytes.HasSuffix(raw, []byte("\n")) {
		raw = append(raw, '\n')
	}
	line, err := json.Marshal(rec.event)
	if err != nil {
		return err
	}
	rec.files["timeline.jsonl"] = append(append(raw, line...), '\n')
	return nil
}

func contextID(prefix, id string, used func(string) bool) string {
	if id != "" {
		return id
	}
	for n := 1; ; n++ {
		id = fmt.Sprintf("%s-%03d", prefix, n)
		if !used(id) {
			return id
		}
	}
}

func upsertContextItem(items []contextItem, fields contextFields, prefix, defaultStatus, ts string) ([]contextItem, string, string) {
	find := func(id string) int {
		return slices.IndexFunc(items, func(v contextItem) bool { return v.ID == id })
	}
	id := contextID(prefix, fields["id"], func(id string) bool { return find(id) >= 0 })
	i := find(id)
	if i < 0 {
		i = len(items)
		items = append(items, contextItem{ID: id, Status: defaultStatus, Scope: "cross-repo"})
	}
	item := &items[i]
	fields.assign("title", &item.Title)
	fields.assign("detail", &item.Detail)
	fields.assign("status", &item.Status)
	fields.assign("scope", &item.Scope)
	item.UpdatedAt = ts
	return items, id, item.Title
}

func splitContextCSV(raw string) []string {
	values := []string{}
	for _, part := range strings.Split(raw, ",") {
		if part = strings.TrimSpace(part); part != "" && !slices.Contains(values, part) {
			values = append(values, part)
		}
	}
	return values
}

func mergeContextValues(old, added []string) []string {
	for _, value := range added {
		if !slices.Contains(old, value) {
			old = append(old, value)
		}
	}
	return old
}

func (r *contextRecording) asset(fields contextFields) error {
	items := r.data.Assets.Items
	find := func(id string) int {
		return slices.IndexFunc(items, func(v contextAsset) bool { return v.ID == id })
	}
	i, byURL := -1, -1
	if id := fields["id"]; id != "" {
		i = find(id)
	}
	if url := fields["url"]; url != "" {
		url = strings.TrimSpace(url)
		byURL = slices.IndexFunc(items, func(v contextAsset) bool { return v.URL == url })
	}
	if i >= 0 && byURL >= 0 && i != byURL {
		return errors.New("asset ID and URL refer to different existing entries")
	}
	if i < 0 {
		i = byURL
	}
	if i < 0 {
		id := contextID("AST", fields["id"], func(id string) bool { return find(id) >= 0 })
		i = len(items)
		items = append(items, contextAsset{ID: id, Tags: []string{}})
	}
	entry := &items[i]
	fields.assign("kind", &entry.Kind)
	fields.assign("title", &entry.Title)
	fields.assign("url", &entry.URL)
	entry.URL = strings.TrimSpace(entry.URL)
	fields.assign("scope", &entry.Scope)
	fields.assign("status", &entry.Status)
	fields.assign("rev", &entry.Rev)
	fields.assign("summary", &entry.Summary)
	entry.Tags = mergeContextValues(entry.Tags, splitContextCSV(fields["tags"]))
	entry.UpdatedAt = r.event.TS
	r.data.Assets.Items = items
	r.event.Ref, r.event.Summary = entry.ID, entry.Title
	return nil
}

func (r *contextRecording) decision(fields contextFields) error {
	items := r.data.Decisions.Items
	find := func(id string) int {
		return slices.IndexFunc(items, func(v contextDecision) bool { return v.ID == id })
	}
	id := contextID("DEC", fields["id"], func(id string) bool { return find(id) >= 0 })
	i := find(id)
	if i < 0 {
		i = len(items)
		items = append(items, contextDecision{
			ID: id, Date: r.date, Status: "active", Durability: "change_only",
			Scope: []string{"cross-repo"}, SourceURLs: []string{},
		})
	}
	entry := &items[i]
	fields.assign("title", &entry.Title)
	fields.assign("decision", &entry.Decision)
	fields.assign("rationale", &entry.Rationale)
	fields.assign("date", &entry.Date)
	fields.assign("status", &entry.Status)
	fields.assign("durability", &entry.Durability)
	if _, err := time.Parse(time.DateOnly, entry.Date); err != nil {
		return errors.New("decision date must be YYYY-MM-DD")
	}
	if scope, ok := fields["scope"]; ok {
		entry.Scope = splitContextCSV(scope)
	}
	// Multiple source URLs may include commas, so preserve flag-value boundaries.
	if urls := fields["source-url"]; urls != "" {
		entry.SourceURLs = mergeContextValues(entry.SourceURLs, strings.Split(urls, "\n"))
	}
	if target := fields["supersedes"]; target != "" {
		n := find(target)
		if target == id || n < 0 {
			return errors.New("--supersedes must refer to a different existing decision")
		}
		if entry.Supersedes != "" && entry.Supersedes != target {
			return errors.New("decision already supersedes another entry")
		}
		old := &items[n]
		if old.SupersededBy != "" && old.SupersededBy != id {
			return errors.New("decision already has a different successor")
		}
		entry.Supersedes = target
		old.Status, old.SupersededBy, old.UpdatedAt = "superseded", id, r.event.TS
	}
	entry.UpdatedAt = r.event.TS
	r.data.Decisions.Items = items
	r.event.Ref, r.event.Summary = id, entry.Title
	return nil
}

func (s contextStore) recordRepo(r *contextRecording, fields contextFields) error {
	name := fields["name"]
	if !safeKey.MatchString(name) {
		return errors.New("--name must be a valid repo name")
	}
	repo, exists := r.data.State.Repos[name]
	if !exists {
		repo.Status = "active"
	}
	fields.assign("role", &repo.Role)
	fields.assign("branch", &repo.Branch)
	fields.assign("target-branch", &repo.TargetBranch)
	fields.assign("status", &repo.Status)
	fields.assign("summary", &repo.Summary)
	fields.assign("mr-url", &repo.MRURL)
	fields.assign("dev-task-url", &repo.DevTaskURL)
	if summary, ok := fields["summary"]; ok && utf8.RuneCountInString(summary) > s.cfg.Context.RepoSummaryMaxRunes {
		return fmt.Errorf("--summary must have at most %d Unicode runes; use --append-note for detail", s.cfg.Context.RepoSummaryMaxRunes)
	}
	if v, ok := fields["external"]; ok {
		repo.External = v == "true"
	}
	repo.UpdatedAt = r.event.TS
	r.data.State.Repos[name] = repo
	r.event.Ref, r.event.Summary = name, contextFallback(fields["summary"], "updated repository")
	if note := fields["append-note"]; note != "" {
		member := filepath.Join("repos", name+".md")
		raw, err := s.read(member)
		if errors.Is(err, os.ErrNotExist) {
			raw = []byte(fmt.Sprintf("# %s\n\n- Role: %s\n- Branch: %s → %s\n\n## Notes\n",
				name, repo.Role, repo.Branch, repo.TargetBranch))
		} else if err != nil {
			return err
		}
		r.files[member] = []byte(fmt.Sprintf("%s\n\n- %s %s\n", strings.TrimRight(string(raw), "\n"), r.date, note))
		r.event.Summary = note
	}
	return nil
}

func (s contextStore) recordTopic(r *contextRecording, fields contextFields) error {
	slug := fields["slug"]
	if !safeKey.MatchString(slug) {
		return errors.New("--slug must be a valid topic name")
	}
	topic := r.data.State.Topics[slug]
	topic.Slug, topic.UpdatedAt = slug, r.event.TS
	fields.assign("title", &topic.Title)
	fields.assign("summary", &topic.Summary)
	member := filepath.Join("topics", slug+".md")
	raw, err := s.read(member)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	body, hasBody := fields["body"]
	if file, ok := fields["body-file"]; ok {
		if hasBody || file == "" {
			return errors.New("provide a non-empty --body-file or --body")
		}
		info, err := os.Stat(s.env.resolvePath(file))
		if err != nil || !info.Mode().IsRegular() {
			return errors.New("--body-file must refer to a readable regular file")
		}
		bodyRaw, err := os.ReadFile(s.env.resolvePath(file))
		if err != nil || !utf8.Valid(bodyRaw) {
			return errors.New("--body-file must be readable UTF-8")
		}
		body, hasBody = string(bodyRaw), true
	}
	if hasBody {
		if err := rejectContextSecrets(body); err != nil {
			return err
		}
		r.files[member] = []byte(body)
	} else if raw == nil {
		r.files[member] = []byte(fmt.Sprintf("# %s\n\n%s\n", contextLine(topic.Title), topic.Summary))
	}
	r.data.State.Topics[slug] = topic
	r.event.Ref, r.event.Summary = slug, contextFallback(topic.Summary, topic.Title)
	return nil
}
