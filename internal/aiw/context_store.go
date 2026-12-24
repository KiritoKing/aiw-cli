package aiw

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"
)

var errContextUninitialized = errors.New("no Change context initialized; run aiw context init")

type contextStore struct {
	root, dir string
	cfg       ProjectConfig
	env       commandEnv
}

func newContextStore(r commandEnv, root string, cfg ProjectConfig) contextStore {
	cfg.Context = cfg.Context.withDefaults()
	return contextStore{root: root, dir: filepath.Join(root, ".aiw", "context"), cfg: cfg, env: r}
}

func (s contextStore) withLock(action func() error) error {
	home, err := s.env.dataHome()
	if err != nil {
		return err
	}
	return s.env.withLock(filepath.Join(home, "context-locks", hash(s.root)+".lock"), action)
}

func contextRelativePath(relative string) bool {
	return relative != "" && filepath.IsLocal(relative) && relative != "." &&
		filepath.Clean(relative) == relative && !strings.ContainsAny(relative, "\\:\x00\r\n\t")
}

// contextSafePath allows missing destinations and rejects symlinks in every component.
func contextSafePath(root, relative string) (string, error) {
	if !contextRelativePath(relative) {
		return "", errors.New("invalid context path: expected a relative path inside the Agent Repo")
	}
	current := root
	parts := strings.Split(relative, string(filepath.Separator))
	for i, part := range parts {
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if os.IsNotExist(err) {
			return filepath.Join(root, relative), nil
		}
		if err != nil {
			return "", err
		}
		if info.Mode()&os.ModeSymlink != 0 || (i < len(parts)-1 && !info.IsDir()) {
			return "", errors.New("context path contains a symlink or non-directory parent")
		}
	}
	return current, nil
}

func (s contextStore) path(name string) (string, error) {
	if !contextRelativePath(name) {
		return "", errors.New("invalid context member path")
	}
	return contextSafePath(s.root, filepath.Join(".aiw", "context", name))
}

func (s contextStore) read(name string) ([]byte, error) {
	p, err := s.path(name)
	if err != nil {
		return nil, err
	}
	return readContextRegular(p)
}

func openContextRegular(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		_ = f.Close()
		if err != nil {
			return nil, err
		}
		return nil, errors.New("context member is not a regular file")
	}
	return f, nil
}

func readContextRegular(path string) ([]byte, error) {
	f, err := openContextRegular(path)
	if err != nil {
		return nil, err
	}
	data, err := io.ReadAll(f)
	return data, errors.Join(err, f.Close())
}

func decodeContextJSON(raw []byte, target any) error {
	if !utf8.Valid(raw) {
		return errors.New("invalid UTF-8")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		// Decoder diagnostics can include stored field names and values.
		return errors.New("invalid JSON for context schema v1")
	}
	var extra json.RawMessage
	if err := decoder.Decode(&extra); err != io.EOF {
		return errors.New("expected one JSON value")
	}
	return nil
}

func readContextJSON(s contextStore, name string, target any) error {
	raw, err := s.read(name)
	if err == nil {
		err = decodeContextJSON(raw, target)
	}
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

func (s contextStore) load() (contextData, error) {
	var d contextData
	if err := readContextJSON(s, "state.json", &d.State); err != nil {
		if os.IsNotExist(errors.Unwrap(err)) {
			return d, fmt.Errorf("%w: %w", errContextUninitialized, err)
		}
		return d, err
	}
	if err := readContextJSON(s, "assets.json", &d.Assets); err != nil {
		return d, err
	}
	if err := readContextJSON(s, "decisions.json", &d.Decisions); err != nil {
		return d, err
	}
	if d.State.Version != contextVersion || d.Assets.Version != contextVersion || d.Decisions.Version != contextVersion {
		return d, errors.New("unsupported Change context schema version; expected 1")
	}
	if d.State.Requirements == nil || d.State.OpenItems == nil || d.State.Repos == nil ||
		d.Assets.Items == nil || d.Decisions.Items == nil {
		return d, errors.New("missing or null Change context collection")
	}
	if d.State.Topics == nil {
		d.State.Topics = map[string]contextTopic{}
	}
	for i := range d.Decisions.Items {
		if d.Decisions.Items[i].Durability == "" {
			d.Decisions.Items[i].Durability = "change_only"
		}
	}
	return d, nil
}

func (s contextStore) timeline() ([]contextEvent, error) {
	raw, err := s.read("timeline.jsonl")
	if err != nil {
		return nil, err
	}
	return parseContextTimeline(raw)
}

func parseContextTimeline(raw []byte) ([]contextEvent, error) {
	events := []contextEvent{}
	for i, line := range bytes.Split(raw, []byte("\n")) {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		var event contextEvent
		if err := decodeContextJSON(line, &event); err != nil || event.TS == "" || event.Kind == "" || event.Ref == "" {
			return nil, fmt.Errorf("timeline.jsonl: invalid event at line %d", i+1)
		}
		events = append(events, event)
	}
	return events, nil
}

func (s contextStore) createDirs() error {
	for _, sub := range []string{"repos", "topics"} {
		p, err := s.path(sub)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(p, 0755); err != nil {
			return err
		}
	}
	return nil
}

func (s contextStore) initialContextData() (contextData, error) {
	branch, err := s.env.branch(s.root)
	if err != nil {
		return contextData{}, err
	}
	return contextData{
		State: contextState{
			Version: contextVersion, ChangeBranch: branch, Stage: "discovery",
			Requirements: []contextItem{}, OpenItems: []contextItem{},
			Repos: map[string]contextRepo{}, Topics: map[string]contextTopic{},
		},
		Assets:    contextCollection[contextAsset]{Version: contextVersion, Items: []contextAsset{}},
		Decisions: contextCollection[contextDecision]{Version: contextVersion, Items: []contextDecision{}},
	}, nil
}

func (s contextStore) initialize(fields contextFields) error {
	if err := fields.checkSecrets(); err != nil {
		return err
	}
	statePath, err := s.path("state.json")
	if err != nil {
		return err
	}
	d, err := s.load()
	created := errors.Is(err, os.ErrNotExist)
	if created {
		// A missing collection in an existing context is an integrity failure.
		if _, stateErr := os.Lstat(statePath); !os.IsNotExist(stateErr) {
			return err
		}
		d, err = s.initialContextData()
		if err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	if err := s.scanWritableContext(); err != nil {
		return err
	}

	before := d.State
	applyContextMeta(&d.State, fields)
	changed := created || before.Title != d.State.Title || before.Goal != d.State.Goal ||
		before.Stage != d.State.Stage || before.Focus != d.State.Focus
	if changed {
		d.State.UpdatedAt = time.Now().Format(time.RFC3339)
	}
	files := map[string][]byte{}
	if created {
		if err := putContextJSON(files, "assets.json", d.Assets); err != nil {
			return err
		}
		if err := putContextJSON(files, "decisions.json", d.Decisions); err != nil {
			return err
		}
	}
	if _, err := s.read("timeline.jsonl"); errors.Is(err, os.ErrNotExist) {
		files["timeline.jsonl"] = []byte{}
	} else if err != nil {
		return err
	}
	if changed {
		if err := putContextJSON(files, "state.json", d.State); err != nil {
			return err
		}
	}
	s.renderInto(d, files)
	if err := s.createDirs(); err != nil {
		return err
	}
	if err := s.writeFiles(files); err != nil {
		return err
	}
	return s.result("initialized", files["index.md"], map[string]any{"context_dir": s.dir})
}

func putContextJSON(files map[string][]byte, name string, value any) error {
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	files[name] = append(raw, '\n')
	return nil
}

func (s contextStore) result(action string, index []byte, details map[string]any) error {
	tokens, err := countRulesTokens(string(index), "o200k_base")
	if err != nil {
		return err
	}
	if s.env.jsonOutput {
		details["status"], details["action"] = "ok", action
		details["index_bytes"], details["index_tokens"] = len(index), tokens
		return s.env.writeJSON(details)
	}
	_, err = fmt.Fprintf(s.env.Out, "%s (%d bytes, %d o200k_base tokens)\n", action, len(index), tokens)
	return err
}

// Stage and sync every replacement before changing any of the live files.
func (s contextStore) writeFiles(files map[string][]byte) error {
	type replacement struct{ path, temp string }
	updates := make([]replacement, 0, len(files))
	defer func() {
		for _, update := range updates {
			_ = os.Remove(update.temp)
		}
	}()
	names := make([]string, 0, len(files))
	for name, data := range files {
		if hits := contextFileSecretKinds(name, data); len(hits) != 0 {
			return fmt.Errorf("refused suspected credentials (%s)", strings.Join(hits, ", "))
		}
		names = append(names, name)
	}
	if index, ok := files["index.md"]; ok {
		if _, err := countRulesTokens(string(index), "o200k_base"); err != nil {
			return err
		}
	}
	sort.Strings(names)
	// The state file is the presence marker used by the close gate.
	if i := slices.Index(names, "state.json"); i >= 0 {
		names = append(slices.Delete(names, i, i+1), "state.json")
	}
	for _, name := range names {
		path, err := s.path(name)
		if err != nil {
			return err
		}
		mode := os.FileMode(0644)
		if info, err := os.Lstat(path); err == nil {
			if !info.Mode().IsRegular() {
				return errors.New("refusing to replace non-regular context member")
			}
			mode = info.Mode().Perm()
			current, err := readContextRegular(path)
			if err != nil {
				return err
			}
			if bytes.Equal(current, files[name]) {
				continue
			}
		} else if !os.IsNotExist(err) {
			return err
		}
		tmp, err := os.CreateTemp(filepath.Dir(path), ".aiw-context-*")
		if err != nil {
			return err
		}
		updates = append(updates, replacement{path: path, temp: tmp.Name()})
		writeErr := writeContextTemp(tmp, files[name], mode)
		if err := errors.Join(writeErr, tmp.Close()); err != nil {
			return err
		}
	}
	for _, update := range updates {
		relative, err := filepath.Rel(s.root, update.path)
		if err != nil {
			return err
		}
		if _, err := contextSafePath(s.root, relative); err != nil {
			return err
		}
		if err := os.Rename(update.temp, update.path); err != nil {
			return err
		}
	}
	return nil
}

func writeContextTemp(file *os.File, data []byte, mode os.FileMode) error {
	if _, err := file.Write(data); err != nil {
		return err
	}
	if err := file.Chmod(mode); err != nil {
		return err
	}
	return file.Sync()
}

var contextSecretPatterns = []struct {
	kind    string
	pattern *regexp.Regexp
}{
	{"JWT", regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{6,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\b`)},
	{"Bearer token", regexp.MustCompile(`(?i)\bBearer[ \t]+[A-Za-z0-9._~+/-]{12,}`)},
	{"private key", regexp.MustCompile(`-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----`)},
	{"PAT", regexp.MustCompile(`\b(?:gh[pousr]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,}|glpat-[A-Za-z0-9_-]{16,})\b`)},
	{"API key", regexp.MustCompile(`\bsk-[A-Za-z0-9_-]{20,}\b`)},
	{"AWS key", regexp.MustCompile(`\b(?:AKIA|ASIA)[A-Z0-9]{16}\b`)},
}

var contextInlineCredential = regexp.MustCompile(`(?i)\b(?:cookie|password|authorization|session_id|x-jwt-token|secret_key|access_token)["']?[ \t]*[:=][ \t]*["']?([^\s"'` + "`" + `<>{}\[\]]{12,})`)
var environmentReference = regexp.MustCompile(`^\$[A-Za-z_][A-Za-z0-9_]*$`)

func contextSecretKinds(text string) []string {
	var hits []string
	for _, entry := range contextSecretPatterns {
		if entry.pattern.MatchString(text) {
			hits = append(hits, entry.kind)
		}
	}
	for _, match := range contextInlineCredential.FindAllStringSubmatch(text, -1) {
		// Signature checks above still detect recognizable secrets anywhere.
		if !environmentReference.MatchString(match[1]) {
			hits = append(hits, "inline credential")
			break
		}
	}
	return hits
}

func rejectContextSecrets(values ...string) error {
	var hits []string
	for _, value := range values {
		hits = append(hits, contextSecretKinds(value)...)
	}
	if len(hits) == 0 {
		return nil
	}
	sort.Strings(hits)
	return fmt.Errorf("refused suspected credentials (%s)", strings.Join(slices.Compact(hits), ", "))
}

func contextFileSecretKinds(name string, raw []byte) []string {
	hits := contextSecretKinds(string(raw))
	scan := func(data []byte) {
		var decoded any
		if err := json.Unmarshal(data, &decoded); err == nil {
			hits = append(hits, decodedContextSecrets(decoded)...)
		}
	}
	switch filepath.Ext(name) {
	case ".json":
		scan(raw)
	case ".jsonl":
		for _, line := range bytes.Split(raw, []byte("\n")) {
			scan(line)
		}
	}
	sort.Strings(hits)
	return slices.Compact(hits)
}

func decodedContextSecrets(value any) []string {
	var hits []string
	switch v := value.(type) {
	case string:
		return contextSecretKinds(v)
	case []any:
		for _, child := range v {
			hits = append(hits, decodedContextSecrets(child)...)
		}
	case map[string]any:
		for key, child := range v {
			hits = append(hits, contextSecretKinds(key)...)
			if text, ok := child.(string); ok {
				hits = append(hits, contextSecretKinds(key+"="+text)...)
			}
			hits = append(hits, decodedContextSecrets(child)...)
		}
	}
	return hits
}

func rejectContextValueSecrets(value any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	if hits := contextFileSecretKinds("value.json", raw); len(hits) != 0 {
		return fmt.Errorf("refused suspected credentials (%s)", strings.Join(hits, ", "))
	}
	return nil
}
