package aiw

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf8"
)

type rulesOutput struct {
	requested, target, text string
	info                    os.FileInfo
}

func readRulesInfo(path string) (os.FileInfo, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("expected a regular file: %s", path)
	}
	return info, nil
}

func readRulesText(path string, info os.FileInfo) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil {
		return "", err
	}
	if !sameRulesFile(info, opened) {
		return "", fmt.Errorf("file changed concurrently before reading: %s", path)
	}
	data, err := io.ReadAll(f)
	if err != nil {
		return "", err
	}
	after, err := f.Stat()
	if err != nil {
		return "", err
	}
	if !sameRulesFile(opened, after) {
		return "", fmt.Errorf("file changed concurrently while reading: %s", path)
	}
	if !utf8.Valid(data) {
		return "", fmt.Errorf("invalid UTF-8 in %s", path)
	}
	return string(data), nil
}

func readRulesOutput(requested string) (rulesOutput, error) {
	state := rulesOutput{requested: requested}
	info, err := os.Lstat(requested)
	if os.IsNotExist(err) {
		state.target, err = prospectiveRulesPath(requested)
		return state, err
	}
	if err != nil {
		return state, err
	}
	state.target, err = filepath.EvalSymlinks(requested)
	if err != nil {
		if os.IsNotExist(err) && info.Mode()&os.ModeSymlink != 0 {
			return state, fmt.Errorf("dangling output symlink: %s", requested)
		}
		return state, err
	}
	state.info, err = readRulesInfo(state.target)
	if err != nil {
		return state, err
	}
	state.text, err = readRulesText(state.target, state.info)
	return state, err
}

// Resolve a missing output through its nearest existing directory.
func prospectiveRulesPath(path string) (string, error) {
	parent := filepath.Dir(path)
	real, err := filepath.EvalSymlinks(parent)
	if os.IsNotExist(err) {
		// Reject a dangling parent symlink rather than treating it as a missing directory.
		if _, probe := os.Lstat(parent); !os.IsNotExist(probe) {
			return "", err
		}
		real, err = prospectiveRulesPath(parent)
	}
	if err != nil {
		return "", err
	}
	return filepath.Join(real, filepath.Base(path)), nil
}

func (cfg rulesConfig) protectSources(state rulesOutput) error {
	const message = "output must not overwrite rule sources"
	config, err := os.Stat(cfg.configPath)
	if err != nil {
		return err
	}
	if state.target == cfg.configPath || (state.info != nil && os.SameFile(state.info, config)) {
		return errors.New(message)
	}
	sections, err := os.Stat(filepath.Join(cfg.dir, "sections"))
	if err != nil {
		return err
	}
	if err := rejectRulesSourcePath(state.target, sections, message); err != nil {
		return err
	}
	if state.requested != state.target {
		return rejectRulesSourcePath(state.requested, sections, message)
	}
	return nil
}

func rejectRulesSourcePath(path string, sections os.FileInfo, message string) error {
	// Compare directory identity to detect aliases and case-insensitive path spellings.
	for dir := filepath.Dir(path); ; dir = filepath.Dir(dir) {
		info, err := os.Stat(dir)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		if err == nil && os.SameFile(info, sections) {
			return errors.New(message)
		}
		if filepath.Dir(dir) == dir {
			return nil
		}
	}
}

func sameRulesFile(a, b os.FileInfo) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return os.SameFile(a, b) && a.Mode() == b.Mode() && a.Size() == b.Size() && a.ModTime().Equal(b.ModTime())
}

func (state rulesOutput) verify() error {
	latest, err := readRulesOutput(state.requested)
	if err != nil {
		return fmt.Errorf("cannot revalidate output: %w", err)
	}
	if latest.target != state.target || latest.text != state.text || !sameRulesFile(latest.info, state.info) {
		return fmt.Errorf("output changed concurrently: %s", state.requested)
	}
	return nil
}

func (state rulesOutput) write(text string) error {
	if err := state.verify(); err != nil {
		return err
	}
	parent := filepath.Dir(state.target)
	if err := os.MkdirAll(parent, 0755); err != nil {
		return err
	}
	dir, err := os.Open(parent)
	if err != nil {
		return err
	}
	defer dir.Close()
	// Lock the destination directory for cooperating writers without leaving a lock file.
	if err := syscall.Flock(int(dir.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return fmt.Errorf("cannot lock rules output directory %s: %w", parent, err)
	}
	dirInfo, err := dir.Stat()
	if err != nil {
		return err
	}
	if err := state.verify(); err != nil {
		return err
	}
	temporary, err := os.CreateTemp(parent, ".aiw-rules-*")
	if err != nil {
		return err
	}
	defer temporary.Close()
	tmpInfo, err := temporary.Stat()
	if err != nil {
		return err
	}
	tmp := temporary.Name()
	defer func() {
		if current, err := os.Lstat(tmp); err == nil && os.SameFile(tmpInfo, current) {
			_ = os.Remove(tmp)
		}
	}()

	mode := os.FileMode(0644)
	if state.info != nil {
		mode = state.info.Mode().Perm()
	}
	if _, err := strings.NewReader(text).WriteTo(temporary); err != nil {
		return err
	}
	if err := temporary.Chmod(mode); err != nil {
		return err
	}
	if err := temporary.Sync(); err != nil {
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	if err := state.verify(); err != nil {
		return err
	}
	currentDir, err := os.Lstat(parent)
	if err != nil {
		return err
	}
	if !os.SameFile(currentDir, dirInfo) {
		return fmt.Errorf("output parent changed concurrently: %s", parent)
	}
	currentTmp, err := os.Lstat(tmp)
	if err != nil {
		return err
	}
	if !os.SameFile(currentTmp, tmpInfo) {
		return fmt.Errorf("temporary output changed concurrently: %s", tmp)
	}
	return os.Rename(tmp, state.target)
}
