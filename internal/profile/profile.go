// Package profile remembers which saved state each folder uses.
package profile

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
)

// Shared names the state used by folders that have no profile.
const Shared = "shared"

var validName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)

// CheckName reports whether name can be used as a profile.
func CheckName(name string) error {
	if !validName.MatchString(name) {
		return fmt.Errorf("%q is not a profile name: use up to 40 lowercase letters, digits and dashes", name)
	}
	return nil
}

// Folders maps absolute folder paths to profile names.
type Folders map[string]string

// File returns the path of the file that holds the folder choices.
func File() (string, error) {
	dir := os.Getenv("XDG_CONFIG_HOME")
	if !filepath.IsAbs(dir) { // The XDG specification says to ignore relative paths.
		home, err := os.UserHomeDir()
		if err != nil {
			return "", errors.New("cannot find your home directory; is HOME set?")
		}
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "safeclaude", "profiles.json"), nil
}

// Load reads the folder choices. A file that cannot be trusted is an error:
// ignoring it would silently mix the state of separate profiles.
func Load() (Folders, error) {
	file, err := File()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		// A link to a missing file is a broken setup, not an absent one.
		if _, lerr := os.Lstat(file); lerr != nil {
			return Folders{}, nil
		}
	}
	if err != nil {
		return nil, fmt.Errorf("cannot read your profiles: %w", err)
	}
	f := Folders{}
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("%s is not valid: %w", file, err)
	}
	if f == nil {
		f = Folders{}
	}
	for dir, name := range f {
		if !filepath.IsAbs(dir) {
			return nil, fmt.Errorf("%s: %q is not an absolute path", file, dir)
		}
		if err := CheckName(name); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
	}
	return f, nil
}

// Save replaces the file in one step, so that a launch never reads half of it.
func (f Folders) Save() error {
	file, err := File()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	if real, err := filepath.EvalSymlinks(file); err == nil {
		file = real // Keep a link into a dotfiles repository.
	}
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(file), ".profiles-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(append(data, '\n'))
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), file)
}

// Find returns the choice that applies to dir: its own, or that of the closest
// parent. The folder is empty when there is none.
func (f Folders) Find(dir string) (folder, name string) {
	infos := map[string]os.FileInfo{}
	for p := range f {
		if info, err := os.Stat(p); err == nil {
			infos[p] = info
		}
	}
	for _, p := range parents(dir) {
		if n, ok := f[p]; ok {
			return p, n
		}
		// Compare file identity as well as names: macOS paths ignore case.
		info, err := os.Stat(p)
		if err != nil {
			continue
		}
		for entry, ei := range infos {
			if os.SameFile(info, ei) {
				return entry, f[entry]
			}
		}
	}
	return "", ""
}

// CheckHidden returns an error if a sandbox in dir could change the folder
// choices, and so pick the profile of a later session.
func CheckHidden(dir string) error {
	file, err := File()
	if err != nil {
		return err
	}
	info, err := os.Stat(dir)
	if err != nil {
		return err
	}
	// Follow links from the deepest part that exists; the rest may come later.
	paths := parents(file)
	for _, p := range paths {
		if real, err := filepath.EvalSymlinks(p); err == nil {
			paths = append(paths, parents(real)...)
			break
		}
	}
	for _, p := range paths {
		if pi, err := os.Stat(p); err == nil && os.SameFile(info, pi) {
			return fmt.Errorf("refusing to expose %s to Claude: it holds safeclaude's own settings; cd into a project directory first", dir)
		}
	}
	return nil
}

// parents returns p followed by each directory above it.
func parents(p string) []string {
	all := []string{p}
	for p != filepath.Dir(p) {
		p = filepath.Dir(p)
		all = append(all, p)
	}
	return all
}
