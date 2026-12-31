// Package sandbox decides what the container may see and builds the docker
// command that enforces it.
package sandbox

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// reserved paths belong to the host system or to the container image, where a
// mount would hide files the container needs.
var reserved = []string{
	"/proc", "/sys", "/dev", "/etc", "/boot", "/bin", "/sbin", "/lib", "/lib64",
	"/usr/bin", "/usr/sbin", "/usr/lib", "/usr/share", "/usr/local/bin", "/safeclaude",
}

// ResolveProject returns the current directory with symlinks resolved, or an
// error if mounting it would expose more than one project.
func ResolveProject() (string, error) {
	dir, err := CurrentDir()
	if err != nil {
		return "", err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", errors.New("cannot find your home directory; is HOME set?")
	}
	return dir, checkProject(dir, home)
}

// CurrentDir returns the current directory with symlinks resolved.
func CurrentDir() (string, error) {
	wd, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("cannot read the current directory: %w", err)
	}
	dir, err := filepath.EvalSymlinks(wd)
	if err != nil {
		return "", fmt.Errorf("cannot resolve the current directory: %w", err)
	}
	return dir, nil
}

func checkProject(dir, home string) error {
	const hint = "; cd into a project directory first"
	if dir == "/" || filepath.Dir(dir) == "/" {
		return fmt.Errorf("refusing to expose %s to Claude: it is a top-level directory%s", dir, hint)
	}
	for _, r := range reserved {
		if dir == r || strings.HasPrefix(dir, r+"/") {
			return fmt.Errorf("refusing to run in %s: it is a system directory%s", dir, hint)
		}
	}
	// Compare file identity rather than names: macOS paths ignore case.
	info, err := os.Stat(dir)
	if err != nil {
		return err
	}
	if resolved, err := filepath.EvalSymlinks(home); err == nil {
		home = resolved
	}
	for p := home; ; p = filepath.Dir(p) {
		if pi, err := os.Stat(p); err == nil && os.SameFile(info, pi) {
			return fmt.Errorf("refusing to expose %s to Claude: it contains your whole home directory%s", dir, hint)
		}
		if p == filepath.Dir(p) {
			return nil
		}
	}
}
