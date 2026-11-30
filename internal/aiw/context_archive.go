package aiw

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

type contextArchiveOptions struct {
	ID, Outcome, Promoted string
	Force                 bool
}

var contextArchiveIDPattern = regexp.MustCompile(`^[0-9]{4}-(0[1-9]|1[0-2])-[a-z0-9]+(?:-[a-z0-9]+)*$`)
var contextArchiveSlugSeparator = regexp.MustCompile(`[^a-z0-9]+`)

func validateArchiveID(id string) error {
	if len(id) > 100 || !contextArchiveIDPattern.MatchString(id) {
		return errors.New("archive ID must use YYYY-MM-slug with a valid month and lowercase slug")
	}
	return rejectContextSecrets(id)
}

func (s contextStore) defaultArchiveID(d contextData) string {
	branch := d.State.ChangeBranch
	if branch == "" {
		branch, _ = s.env.branch(s.root)
	}
	raw := contextFallback(branch, s.cfg.Name)
	slug := strings.Trim(contextArchiveSlugSeparator.ReplaceAllString(strings.ToLower(raw), "-"), "-")
	if len(slug) > 75 {
		slug = strings.TrimRight(slug[:75], "-") + "-" + hash(raw)
	}
	return time.Now().Format("2006-01") + "-" + contextFallback(slug, "change-"+hash(raw))
}

func (s contextStore) archive(o contextArchiveOptions) error {
	if err := rejectContextSecrets(o.ID, o.Outcome, o.Promoted); err != nil {
		return err
	}
	report := s.check(s.cfg.Context.IndexMaxTokens, s.cfg.Context.IndexMaxBytes)
	if report.Unsafe {
		return fmt.Errorf("archive safety check failed: %s", strings.Join(report.Errors, "; "))
	}
	d, loadErr := s.load()
	if errors.Is(loadErr, errContextUninitialized) {
		return loadErr
	}
	if !o.Force && len(report.Errors) > 0 {
		return fmt.Errorf("context check failed: %s (use --force only for non-security failures)", strings.Join(report.Errors, "; "))
	}

	if o.ID == "" {
		o.ID = s.defaultArchiveID(d)
	}
	if err := validateArchiveID(o.ID); err != nil {
		return err
	}
	if err := rejectContextSecrets(d.State.ChangeBranch, d.State.Title); err != nil {
		return err
	}
	snapshot, err := freezeContextFiles(s.root, filepath.Join(".aiw", "context"))
	if err != nil {
		return err
	}
	if len(snapshot) == 0 {
		return errors.New("no active Change context to archive")
	}
	if _, found := snapshot["summary.md"]; found {
		return errors.New("active context contains reserved archive member summary.md")
	}
	summary := contextArchiveSummary(d, loadErr, o, report)
	if err := rejectContextSecrets(summary); err != nil {
		return err
	}
	dir, err := contextSafePath(s.root, s.cfg.Context.ArchiveDir)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	destination, err := contextSafePath(s.root, filepath.Join(s.cfg.Context.ArchiveDir, o.ID+".zip"))
	if err != nil {
		return err
	}
	stage, err := stageContextArchive(dir, snapshot, []byte(summary))
	if err != nil {
		return err
	}
	defer os.Remove(stage)
	if err := os.Link(stage, destination); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return errors.New("archive already exists; refusing to overwrite it")
		}
		return fmt.Errorf("publish archive: %w", err)
	}
	activeCleared := false
	defer func() {
		if !activeCleared {
			_ = os.Remove(destination)
		}
	}()
	if err := syncContextDirectory(dir); err != nil {
		return err
	}
	if err := validateContextZip(destination); err != nil {
		return err
	}

	// Move the exact verified source out of the active slot, then verify again
	// before deleting it so edits outside the CLI lock are not lost.
	holding, err := os.MkdirTemp(filepath.Dir(s.dir), ".context-cleanup-*")
	if err != nil {
		return err
	}
	deferredCleanup := true
	defer func() {
		if deferredCleanup {
			_ = os.Remove(holding)
		}
	}()
	frozen := filepath.Join(holding, "context")
	if err := os.Rename(s.dir, frozen); err != nil {
		return err
	}
	rel, err := filepath.Rel(s.root, frozen)
	if err == nil {
		var moved map[string][]byte
		moved, err = freezeContextFiles(s.root, rel)
		if err == nil && !sameContextSnapshot(snapshot, moved) {
			err = errors.New("active context changed while archiving")
		}
	}
	if err != nil {
		if restoreErr := os.Rename(frozen, s.dir); restoreErr != nil {
			// Keep both copies when restoring the live directory is blocked.
			activeCleared, deferredCleanup = true, false
			return fmt.Errorf("archive written, but active context could not be restored from %s: %w", filepath.Base(holding), err)
		}
		return err
	}
	activeCleared = true
	if err := syncContextDirectory(filepath.Dir(s.dir)); err != nil {
		return fmt.Errorf("archive verified; preserved original context in %s: %w", filepath.Base(holding), err)
	}
	if err := os.RemoveAll(holding); err != nil {
		return fmt.Errorf("archive verified; cleanup incomplete in %s: %w", filepath.Base(holding), err)
	}
	if s.env.jsonOutput {
		return s.env.writeJSON(map[string]any{"status": "ok", "id": o.ID,
			"path": filepath.ToSlash(filepath.Join(s.cfg.Context.ArchiveDir, o.ID+".zip")), "members": len(snapshot) + 1})
	}
	_, err = fmt.Fprintln(s.env.Out, "Archived Change context:", filepath.Join(s.cfg.Context.ArchiveDir, o.ID+".zip"))
	return err
}

func freezeContextFiles(root, relative string) (map[string][]byte, error) {
	tree, err := contextSafePath(root, relative)
	if err != nil {
		return nil, err
	}
	files := map[string][]byte{}
	err = filepath.WalkDir(tree, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(tree, path)
		if err != nil {
			return err
		}
		if err := rejectContextSecrets(rel); err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		member, err := contextSafePath(root, filepath.Join(relative, rel))
		if err != nil {
			return err
		}
		info, err := os.Lstat(member)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return errors.New("archive input contains a non-regular member")
		}
		data, err := readContextRegular(member)
		if err != nil {
			return err
		}
		if len(contextFileSecretKinds(rel, data)) > 0 {
			return errors.New("archive input contains suspected credentials")
		}
		files[filepath.ToSlash(rel)] = data
		return nil
	})
	return files, err
}

func sameContextSnapshot(a, b map[string][]byte) bool {
	if len(a) != len(b) {
		return false
	}
	for name, left := range a {
		if right, ok := b[name]; !ok || !bytes.Equal(left, right) {
			return false
		}
	}
	return true
}

func contextArchiveSummary(d contextData, loadErr error, o contextArchiveOptions, report contextCheck) string {
	var summary strings.Builder
	fmt.Fprintf(&summary, "# Change context archive · %s\n\n", o.ID)
	if d.State.Title != "" {
		fmt.Fprintf(&summary, "- Change: %s\n", contextLine(d.State.Title))
	}
	if d.State.ChangeBranch != "" {
		fmt.Fprintf(&summary, "- Branch: %s\n", contextLine(d.State.ChangeBranch))
	}
	fmt.Fprintf(&summary, "\n## Final delivery\n\n%s\n\n", contextFallback(o.Outcome, "No final outcome recorded."))
	summary.WriteString("## Active decisions\n\n")
	count := 0
	for _, decision := range d.Decisions.Items {
		if decision.Status == "active" {
			fmt.Fprintf(&summary, "- %s · %s — %s\n", decision.ID, contextLine(decision.Title), contextLine(decision.Decision))
			count++
		}
	}
	if loadErr != nil {
		summary.WriteString("Structured context could not be read. See the original archive members.\n")
	} else if count == 0 {
		summary.WriteString("No active decisions recorded.\n")
	}
	fmt.Fprintf(&summary, "\n## Promoted\n\n%s\n\n", contextFallback(o.Promoted, "No evergreen updates recorded."))
	summary.WriteString("## Archive-only and screening results\n\n")
	candidates := contextPromotionCandidates(d.Decisions.Items)
	fmt.Fprintf(&summary, "- %d of %d decisions met the deterministic promotion screen.", len(candidates), len(d.Decisions.Items))
	for _, d := range candidates {
		fmt.Fprintf(&summary, " %s", d.ID)
	}
	summary.WriteByte('\n')
	eligible := make(map[string]bool, len(candidates))
	for _, decision := range candidates {
		eligible[decision.ID] = true
	}
	var archiveOnly []string
	for _, decision := range d.Decisions.Items {
		if !eligible[decision.ID] {
			archiveOnly = append(archiveOnly, decision.ID)
		}
	}
	slices.Sort(archiveOnly)
	for _, id := range archiveOnly {
		fmt.Fprintf(&summary, "- %s retained as Change history.\n", id)
	}
	fmt.Fprintf(&summary, "- Retained %d assets and %d open-item records with the original timeline.\n",
		len(d.Assets.Items), len(d.State.OpenItems))
	for _, issue := range report.Errors {
		fmt.Fprintf(&summary, "- Forced archive check: %s\n", issue)
	}
	for _, warning := range report.Warnings {
		fmt.Fprintf(&summary, "- Archive check warning: %s\n", warning)
	}
	return summary.String()
}

func stageContextArchive(dir string, snapshot map[string][]byte, summary []byte) (string, error) {
	tmp, err := os.CreateTemp(dir, ".aiw-archive-*.tmp")
	if err != nil {
		return "", err
	}
	stage := tmp.Name()
	writer := zip.NewWriter(tmp)
	names := append(sortedContextKeys(snapshot), "summary.md")
	slices.Sort(names)
	for _, name := range names {
		data := snapshot[name]
		if name == "summary.md" {
			data = summary
		}
		header := &zip.FileHeader{Name: name, Method: zip.Deflate}
		header.SetMode(0644)
		header.SetModTime(time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC))
		member, err := writer.CreateHeader(header)
		if err == nil {
			_, err = member.Write(data)
		}
		if err != nil {
			_ = writer.Close()
			_ = tmp.Close()
			_ = os.Remove(stage)
			return "", err
		}
	}
	if err := errors.Join(writer.Close(), tmp.Chmod(0644), tmp.Sync(), tmp.Close()); err != nil {
		_ = os.Remove(stage)
		return "", err
	}
	return stage, nil
}

func validateContextZip(path string) error {
	reader, err := zip.OpenReader(path)
	if err != nil {
		return err
	}
	defer reader.Close()
	if len(reader.File) == 0 {
		return errors.New("verified ZIP has no members")
	}
	for _, member := range reader.File {
		file, err := member.Open()
		if err != nil {
			return err
		}
		_, err = io.Copy(io.Discard, file)
		if err := errors.Join(err, file.Close()); err != nil {
			return err
		}
	}
	return nil
}

func syncContextDirectory(dir string) error {
	file, err := os.Open(dir)
	if err != nil {
		return err
	}
	return errors.Join(file.Sync(), file.Close())
}
