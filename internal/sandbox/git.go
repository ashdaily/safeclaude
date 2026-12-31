package sandbox

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Git describes how a project's git data affects the sandbox.
type Git struct {
	Pin      []string // directories to keep in place
	Protect  []string // paths to mount read-only
	Warnings []string
}

// InspectGit finds git data that lies outside the project and, if protect is
// set, the files inside it that could make the host run code: git executes
// hooks and commands named in its config.
func InspectGit(project string, protect bool) (Git, error) {
	var g Git
	dotgit := filepath.Join(project, ".git")
	info, err := os.Lstat(dotgit)
	if errors.Is(err, fs.ErrNotExist) {
		for p := filepath.Dir(project); p != filepath.Dir(p); p = filepath.Dir(p) {
			if _, err := os.Stat(filepath.Join(p, ".git")); err == nil {
				g.Warnings = append(g.Warnings, fmt.Sprintf("this is a subdirectory of the git repository %s; git will not work inside the sandbox. Run safeclaude from the repository root to use it", p))
				break
			}
		}
		return g, nil
	}
	if err != nil {
		return g, err
	}
	if !info.IsDir() {
		g.Warnings = append(g.Warnings, "this repository keeps its git data in another directory (a worktree or submodule), so git will not work inside the sandbox")
		return g, nil
	}
	if !protect {
		return g, nil
	}

	g.Pin = []string{dotgit}

	// Without a hooks directory there is nothing to mount over, and Claude
	// could create one.
	hooks := filepath.Join(dotgit, "hooks")
	if _, err := os.Lstat(hooks); errors.Is(err, fs.ErrNotExist) {
		if err := os.Mkdir(hooks, 0o755); err != nil {
			return g, fmt.Errorf("cannot protect .git/hooks: %w", err)
		}
	}
	for _, p := range []string{hooks, filepath.Join(dotgit, "config")} {
		info, err := os.Lstat(p)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return g, err
		}
		// Docker follows symlinks in mount sources, which would expose
		// whatever this one points to.
		if info.Mode()&fs.ModeSymlink != 0 {
			g.Warnings = append(g.Warnings, p+" is a symlink, so it is not write-protected")
			continue
		}
		g.Protect = append(g.Protect, p)
	}
	return g, nil
}

// GitIdentity reads the user's commit name and email from the host's git
// config, which the container cannot see.
func GitIdentity(project string) map[string]string {
	get := func(key string) string {
		cmd := exec.Command("git", "config", "--get", key)
		cmd.Dir = project
		out, err := cmd.Output()
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(out))
	}
	name, email := get("user.name"), get("user.email")
	return map[string]string{
		"GIT_AUTHOR_NAME": name, "GIT_COMMITTER_NAME": name,
		"GIT_AUTHOR_EMAIL": email, "GIT_COMMITTER_EMAIL": email,
	}
}
