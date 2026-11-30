package aiw

import (
	"archive/zip"
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"
)

type contextRecallOptions struct {
	Repo, Topic, Kind, Decisions, OpenItems, Query, Archive, File string
	Requirements, History, Archives, IncludeDocs, IncludeArchive  bool
	Limit                                                         int
}

const contextRecallMaxBytes = 8 << 20

func (s contextStore) recall(o contextRecallOptions) error {
	var d contextData
	var err error
	needActive := o.Repo != "" || o.Topic != "" || o.Kind != "" || o.Decisions != "" || o.OpenItems != "" || o.Requirements || o.History || o.Query != ""
	if needActive {
		d, err = s.load()
		docsOnly := o.Query != "" && (o.IncludeDocs || o.IncludeArchive) && o.Repo == "" && o.Topic == "" && o.Kind == "" && o.Decisions == "" && o.OpenItems == "" && !o.Requirements && !o.History
		if err != nil && (!docsOnly || !errors.Is(err, errContextUninitialized)) {
			return err
		}
		if err != nil {
			d = contextData{}
		}
	}
	result := map[string]any{}
	if o.Repo != "" {
		info, ok := d.State.Repos[o.Repo]
		if !ok {
			return fmt.Errorf("repo not found")
		}
		var body string
		b, e := s.read(filepath.Join("repos", o.Repo+".md"))
		if e == nil {
			body = string(b)
		} else if !errors.Is(e, fs.ErrNotExist) {
			return errors.New("repo slice is unreadable")
		}
		if hasSecret("repos/"+o.Repo+".md", []byte(body)) {
			return errors.New("repo slice contains suspected credentials")
		}
		assets := []contextAsset{}
		for _, a := range d.Assets.Items {
			if slices.Contains(splitContextCSV(a.Scope), o.Repo) || slices.Contains(a.Tags, o.Repo) {
				assets = append(assets, a)
			}
		}
		decs := []contextDecision{}
		for _, v := range d.Decisions.Items {
			if v.Status == "active" && (slices.Contains(v.Scope, o.Repo) || slices.Contains(v.Scope, "cross-repo")) {
				decs = append(decs, v)
			}
		}
		items := []contextItem{}
		for _, v := range d.State.OpenItems {
			if (v.Status == "open" || v.Status == "blocked") && (slices.Contains(splitContextCSV(v.Scope), o.Repo) || v.Scope == "" || v.Scope == "cross-repo") {
				items = append(items, v)
			}
		}
		result["repo"] = map[string]any{"name": o.Repo, "summary": info, "slice_markdown": body, "assets": assets, "decisions": decs, "open_items": items}
	}
	if o.Topic != "" {
		t, ok := d.State.Topics[o.Topic]
		if !ok {
			return fmt.Errorf("topic not found")
		}
		b, e := s.read(filepath.Join("topics", o.Topic+".md"))
		if e != nil {
			return errors.New("topic slice is unreadable")
		}
		if hasSecret("topics/"+o.Topic+".md", b) {
			return errors.New("topic contains suspected credentials")
		}
		result["topic"] = map[string]any{"topic": t, "markdown": string(b)}
	}
	if o.Kind != "" {
		kinds := splitContextCSV(o.Kind)
		list := []contextAsset{}
		for _, a := range d.Assets.Items {
			if slices.Contains(kinds, a.Kind) {
				list = append(list, a)
			}
		}
		result["assets"] = list
	}
	if o.Decisions != "" {
		list := []contextDecision{}
		for _, v := range d.Decisions.Items {
			if o.Decisions == "all" || v.Status == o.Decisions {
				list = append(list, v)
			}
		}
		result["decisions"] = list
	}
	if o.OpenItems != "" {
		list := []contextItem{}
		for _, v := range d.State.OpenItems {
			if o.OpenItems == "all" || v.Status == "open" || v.Status == "blocked" {
				list = append(list, v)
			}
		}
		result["open_items"] = list
	}
	if o.Requirements {
		result["requirements"] = d.State.Requirements
	}
	if o.Query != "" {
		q, e := s.query(d, o)
		if e != nil {
			return e
		}
		result["query"] = q
	}
	if o.History {
		events, e := s.timeline()
		if e != nil {
			return e
		}
		n := o.Limit
		if n < 0 {
			return errors.New("limit must be non-negative")
		}
		if n < len(events) {
			events = events[len(events)-n:]
		}
		result["history"] = events
	}
	if o.Archives {
		list, e := s.archiveList()
		if e != nil {
			return e
		}
		result["archives"] = list
	}
	if o.Archive != "" {
		v, e := s.readArchive(o.Archive, o.File)
		if e != nil {
			return e
		}
		result["archive"] = v
	}
	if len(result) == 0 {
		return errors.New("specify a context recall filter")
	}
	if err := rejectContextValueSecrets(result); err != nil {
		return err
	}
	if s.env.jsonOutput {
		return s.env.writeJSON(result)
	}
	return writeRecallText(s.env.Out, result)
}

func hasSecret(name string, b []byte) bool { return len(contextFileSecretKinds(name, b)) > 0 }

func (s contextStore) query(d contextData, o contextRecallOptions) (map[string]any, error) {
	q := strings.ToLower(o.Query)
	match := func(v any) bool { b, _ := json.Marshal(v); return strings.Contains(strings.ToLower(string(b)), q) }
	hits := map[string]any{"assets": filterContext(d.Assets.Items, match), "decisions": filterContext(d.Decisions.Items, match), "requirements": filterContext(d.State.Requirements, match), "open_items": filterContext(d.State.OpenItems, match)}
	if o.IncludeDocs {
		v, e := docHits(s.root, s.cfg.Context.DocsDirs, o.Query)
		if e != nil {
			return nil, e
		}
		hits["docs"] = v
	}
	if o.IncludeArchive {
		v, e := s.searchArchives(o.Query)
		if e != nil {
			return nil, e
		}
		hits["archive_matches"] = v
	}
	hits["repos"] = filterContextMap(d.State.Repos, match)
	hits["topics"] = filterContextMap(d.State.Topics, match)
	slicesHit, e := docHits(s.root, []string{".aiw/context/repos", ".aiw/context/topics"}, o.Query)
	if e != nil {
		return nil, e
	}
	hits["slices"] = slicesHit
	if match(d.State.Title) || match(d.State.Goal) || match(d.State.Stage) || match(d.State.Focus) {
		hits["meta"] = map[string]string{"title": d.State.Title, "goal": d.State.Goal, "stage": d.State.Stage, "focus": d.State.Focus}
	}
	return map[string]any{"keyword": o.Query, "matches": hits}, nil
}

func filterContext[T any](items []T, match func(any) bool) []T {
	out := []T{}
	for _, v := range items {
		if match(v) {
			out = append(out, v)
		}
	}
	return out
}
func filterContextMap[T any](items map[string]T, match func(any) bool) map[string]T {
	out := map[string]T{}
	for name, item := range items {
		if match(name) || match(item) {
			out[name] = item
		}
	}
	return out
}

func writeRecallText(w io.Writer, value any) error {
	result, ok := value.(map[string]any)
	if !ok {
		return errors.New("invalid recall result")
	}
	if len(result) == 1 {
		if archive, ok := result["archive"].(map[string]any); ok {
			_, err := fmt.Fprintln(w, archive["content"])
			return err
		}
	}
	keys := make([]string, 0, len(result))
	for key := range result {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	for _, key := range keys {
		b, err := json.MarshalIndent(result[key], "", "  ")
		if err != nil {
			return err
		}
		if _, err = fmt.Fprintf(w, "## %s\n%s\n\n", key, b); err != nil {
			return err
		}
	}
	return nil
}

type archiveEntry struct {
	ID   string `json:"id"`
	Path string `json:"path"`
	Size int64  `json:"size"`
}

func (s contextStore) archiveDir() (string, error) {
	return contextSafePath(s.root, s.cfg.Context.ArchiveDir)
}
func validRecallArchiveID(id string) bool { return validateArchiveID(id) == nil }
func (s contextStore) archiveList() ([]archiveEntry, error) {
	dir, e := s.archiveDir()
	if e != nil {
		return nil, errors.New("archive directory is unsafe")
	}
	entries, e := os.ReadDir(dir)
	if errors.Is(e, fs.ErrNotExist) {
		return []archiveEntry{}, nil
	}
	if e != nil {
		return nil, e
	}
	out := []archiveEntry{}
	for _, entry := range entries {
		n := entry.Name()
		if !strings.HasSuffix(n, ".zip") {
			continue
		}
		id := strings.TrimSuffix(n, ".zip")
		if !validRecallArchiveID(id) || !entry.Type().IsRegular() {
			continue
		}
		info, e := entry.Info()
		if e != nil {
			return nil, e
		}
		out = append(out, archiveEntry{ID: id, Path: filepath.ToSlash(filepath.Join(s.cfg.Context.ArchiveDir, n)), Size: info.Size()})
	}
	slices.SortFunc(out, func(a, b archiveEntry) int { return strings.Compare(a.ID, b.ID) })
	return out, nil
}
func (s contextStore) openArchive(id string) (*zip.ReadCloser, error) {
	if !validRecallArchiveID(id) {
		return nil, errors.New("invalid archive id")
	}
	p, e := contextSafePath(s.root, filepath.Join(s.cfg.Context.ArchiveDir, id+".zip"))
	if e != nil {
		return nil, errors.New("archive path is unsafe")
	}
	info, e := os.Lstat(p)
	if e != nil {
		return nil, e
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("archive is not a regular file")
	}
	return zip.OpenReader(p)
}
func (s contextStore) readArchive(id, member string) (any, error) {
	if member == "" {
		member = "summary.md"
	}
	if !contextRelativePath(member) {
		return nil, errors.New("invalid archive member path")
	}
	z, e := s.openArchive(id)
	if e != nil {
		return nil, e
	}
	defer z.Close()
	for _, f := range z.File {
		if f.Name != member {
			continue
		}
		if !f.Mode().IsRegular() {
			return nil, errors.New("archive member is not a regular file")
		}
		r, e := f.Open()
		if e != nil {
			return nil, e
		}
		b, e := io.ReadAll(io.LimitReader(r, contextRecallMaxBytes+1))
		_ = r.Close()
		if e != nil {
			return nil, e
		}
		if len(b) > contextRecallMaxBytes {
			return nil, errors.New("archive member exceeds read limit")
		}
		if !utf8.Valid(b) {
			return nil, errors.New("archive member is not UTF-8 text")
		}
		if hasSecret(member, b) {
			return nil, errors.New("archive member contains suspected credentials")
		}
		return map[string]any{"id": id, "file": member, "content": string(b)}, nil
	}
	return nil, errors.New("archive member not found")
}
func (s contextStore) searchArchives(query string) ([]map[string]string, error) {
	entries, e := s.archiveList()
	if e != nil {
		return nil, e
	}
	out := []map[string]string{}
	for _, entry := range entries {
		z, e := s.openArchive(entry.ID)
		if e != nil {
			return nil, errors.New("archive is unreadable")
		}
		for _, f := range z.File {
			ext := strings.ToLower(filepath.Ext(f.Name))
			if !f.Mode().IsRegular() || !contextRelativePath(f.Name) || (ext != ".md" && ext != ".json") {
				continue
			}
			if f.UncompressedSize64 > contextRecallMaxBytes {
				continue
			}
			r, e := f.Open()
			if e != nil {
				z.Close()
				return nil, e
			}
			sc := bufio.NewScanner(io.LimitReader(r, contextRecallMaxBytes+1))
			for line := 1; sc.Scan(); line++ {
				text := sc.Text()
				if !strings.Contains(strings.ToLower(text), strings.ToLower(query)) {
					continue
				}
				if hasSecret(f.Name, []byte(text)) {
					continue
				}
				out = append(out, map[string]string{"archive": entry.ID, "file": f.Name, "line": fmt.Sprint(line), "snippet": contextSnippet(text, query)})
			}
			scanErr := sc.Err()
			_ = r.Close()
			if scanErr != nil {
				z.Close()
				return nil, scanErr
			}
		}
		_ = z.Close()
	}
	return out, nil
}

func docHits(root string, dirs []string, q string) ([]map[string]string, error) {
	out := []map[string]string{}
	for _, dir := range dirs {
		if !contextRelativePath(dir) {
			return nil, errors.New("docs directory is unsafe")
		}
		base, e := contextSafePath(root, dir)
		if e != nil {
			return nil, errors.New("docs directory is unsafe")
		}
		e = filepath.WalkDir(base, func(p string, d os.DirEntry, e error) error {
			if e != nil {
				return e
			}
			if d.Type()&os.ModeSymlink != 0 {
				return nil
			}
			if d.IsDir() || !strings.HasSuffix(strings.ToLower(p), ".md") {
				return nil
			}
			rel, e := filepath.Rel(root, p)
			if e != nil {
				return e
			}
			safe, e := contextSafePath(root, rel)
			if e != nil {
				return e
			}
			info, e := os.Lstat(safe)
			if e != nil {
				return e
			}
			if !info.Mode().IsRegular() {
				return nil
			}
			f, e := openContextRegular(safe)
			if e != nil {
				return e
			}
			sc := bufio.NewScanner(f)
			for n := 1; sc.Scan(); n++ {
				line := sc.Text()
				if strings.Contains(strings.ToLower(line), strings.ToLower(q)) && !hasSecret(rel, []byte(line)) {
					out = append(out, map[string]string{"path": filepath.ToSlash(rel), "line": fmt.Sprint(n), "snippet": contextSnippet(line, q)})
				}
			}
			scanErr := sc.Err()
			closeErr := f.Close()
			return errors.Join(scanErr, closeErr)
		})
		if e != nil && !errors.Is(e, fs.ErrNotExist) {
			return nil, e
		}
	}
	return out, nil
}

func contextSnippet(line, keyword string) string {
	const limit = 240
	runes := []rune(contextLine(line))
	if len(runes) <= limit {
		return string(runes)
	}
	lower := strings.ToLower(string(runes))
	match := strings.Index(lower, strings.ToLower(contextLine(keyword)))
	start := 0
	if match > 0 {
		start = max(0, utf8.RuneCountInString(lower[:match])-60)
	}
	end := min(len(runes), start+limit)
	snippet := string(runes[start:end])
	if start > 0 {
		snippet = "…" + snippet
	}
	if end < len(runes) {
		snippet += "…"
	}
	return snippet
}
