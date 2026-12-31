// Package importer copies a user's Claude Code configuration into the sandbox.
// It only reads from the host, and only what is on its allowlists: anything it
// does not recognise is left out and reported.
package importer

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// maxBytes bounds an import, so that a stray link cannot pull in a huge tree.
const maxBytes = 50 << 20

// items are the user-written files and directories of a Claude config directory.
var items = []string{
	"CLAUDE.md", "keybindings.json",
	"agents", "commands", "output-styles", "rules", "skills", "themes", "workflows",
}

// safeSettings are preferences that run nothing, hold no secrets and do not
// refer to host paths.
var safeSettings = []string{
	"alwaysThinkingEnabled", "attribution", "autoCompactEnabled", "autoMemoryEnabled", "autoMode",
	"cleanupPeriodDays", "disableAutoMode", "editorMode", "effortLevel", "includeCoAuthoredBy",
	"includeGitInstructions", "language", "model", "outputStyle", "prefersReducedMotion",
	"respectGitignore", "showThinkingSummaries", "showTurnDuration", "spinnerTipsEnabled",
	"spinnerTipsOverride", "spinnerVerbs", "terminalProgressBarEnabled", "theme", "verbose",
	"viewMode", "voice", "voiceEnabled",
}

var safePermissions = []string{"allow", "ask", "deny", "defaultMode", "disableAutoMode", "disableBypassPermissionsMode"}

// File is one file to copy.
type File struct {
	Dest string // slash-separated, relative to the config directory
	Src  string
	Exec bool
	Size int64
}

// Item summarises the files that came from one entry of the config directory.
type Item struct {
	Name  string
	Files int
	Links []string // where symlinks that were followed lead
}

// Server is one MCP server from the user's configuration.
type Server struct {
	Name   string
	Config json.RawMessage
	Detail string   // what to show the user; never contains secrets
	Vars   []string // environment variables it refers to
	Reason string   // why it is not offered by default, or ""
}

// Plan is everything an import could copy.
type Plan struct {
	Items           []Item
	Files           []File
	Settings        map[string]json.RawMessage
	SkippedSettings []string
	Servers         []Server
	ProjectServers  int // servers defined for single projects, which are not imported
	Notes           []string

	size int64
}

// Empty reports whether there is nothing to copy.
func (p *Plan) Empty() bool {
	return len(p.Files) == 0 && len(p.Settings) == 0 && len(p.Servers) == 0
}

// Locate returns the host's Claude config directory and state file.
func Locate() (configDir, stateFile string, err error) {
	if d := os.Getenv("CLAUDE_CONFIG_DIR"); d != "" {
		return d, filepath.Join(d, ".claude.json"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", "", err
	}
	return filepath.Join(home, ".claude"), filepath.Join(home, ".claude.json"), nil
}

// NewPlan reads the host's configuration and decides what may be copied.
func NewPlan(configDir, stateFile string) (*Plan, error) {
	p := &Plan{Settings: map[string]json.RawMessage{}}
	for _, name := range items {
		if err := p.addItem(configDir, name); err != nil {
			return nil, err
		}
	}
	if err := p.addSettings(filepath.Join(configDir, "settings.json")); err != nil {
		return nil, err
	}
	if err := p.addServers(stateFile); err != nil {
		return nil, err
	}
	return p, nil
}

func (p *Plan) addItem(configDir, name string) error {
	src := filepath.Join(configDir, name)
	item := Item{Name: name}
	real, info, err := p.follow(configDir, src, &item)
	if err != nil || info == nil {
		return err
	}
	before := len(p.Files)
	if !info.IsDir() {
		err = p.addFile(name, real, info)
	} else {
		var entries []fs.DirEntry
		if entries, err = os.ReadDir(real); err != nil {
			return err
		}
		for _, e := range entries {
			// skills/synced is downloaded from claude.ai, which the sandbox
			// does for itself after login.
			if strings.HasPrefix(e.Name(), ".") || name == "skills" && e.Name() == "synced" {
				continue
			}
			child, info, ferr := p.follow(configDir, filepath.Join(real, e.Name()), &item)
			if ferr != nil {
				return ferr
			}
			if info == nil {
				continue
			}
			if err = p.addTree(name+"/"+e.Name(), child, info); err != nil {
				return err
			}
		}
	}
	if err != nil {
		return err
	}
	if item.Files = len(p.Files) - before; item.Files > 0 {
		p.Items = append(p.Items, item)
	}
	return nil
}

// follow resolves path if it is a symlink, which is common for configuration
// kept in a dotfiles repository, and records where it leads. It returns nil
// info for anything that should be left out.
func (p *Plan) follow(configDir, path string, item *Item) (string, fs.FileInfo, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil, nil
	}
	if err != nil || info.Mode()&fs.ModeSymlink == 0 {
		return path, info, err
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		p.note("%s is a broken link", path)
		return "", nil, nil
	}
	if cfg, err := filepath.EvalSymlinks(configDir); err == nil {
		if rel, err := filepath.Rel(real, cfg); err == nil && rel != ".." && !strings.HasPrefix(rel, "../") {
			p.note("%s links to %s, which contains your whole Claude folder", path, real)
			return "", nil, nil
		}
	}
	if info, err = os.Stat(real); err != nil {
		return "", nil, err
	}
	item.Links = append(item.Links, real)
	return real, info, nil
}

func (p *Plan) addTree(dest, src string, info fs.FileInfo) error {
	if !info.IsDir() {
		return p.addFile(dest, src, info)
	}
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != src && (d.Name() == ".git" || d.Name() == "node_modules") {
				return filepath.SkipDir
			}
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		return p.addFile(dest+"/"+filepath.ToSlash(rel), path, info)
	})
}

func (p *Plan) addFile(dest, src string, info fs.FileInfo) error {
	base := filepath.Base(src)
	switch {
	case base == ".DS_Store" || base == ".git":
		return nil
	case base == ".env" || strings.HasPrefix(base, ".env."):
		p.note("%s was left out because it may hold secrets", src)
		return nil
	case info.Mode()&fs.ModeSymlink != 0:
		p.note("%s is a nested link", src)
		return nil
	case !info.Mode().IsRegular():
		return nil
	}
	p.size += info.Size()
	if p.size > maxBytes {
		return fmt.Errorf("your Claude configuration is larger than %d MB (at %s); move large files out of it and try again", maxBytes>>20, src)
	}
	p.Files = append(p.Files, File{Dest: dest, Src: src, Exec: info.Mode()&0o100 != 0, Size: info.Size()})
	return nil
}

func (p *Plan) addSettings(path string) error {
	var all map[string]json.RawMessage
	if ok, err := readJSON(path, &all); !ok {
		return err
	}
	for key, value := range all {
		switch {
		case slices.Contains(safeSettings, key):
			p.Settings[key] = value
		case key == "permissions":
			if err := p.addPermissions(path, value); err != nil {
				return err
			}
		case key == "env":
			var env map[string]json.RawMessage
			if json.Unmarshal(value, &env) == nil {
				for name := range env {
					p.SkippedSettings = append(p.SkippedSettings, "env."+name)
				}
			}
		case key != "$schema":
			p.SkippedSettings = append(p.SkippedSettings, key)
		}
	}
	sort.Strings(p.SkippedSettings)
	return nil
}

func (p *Plan) addPermissions(path string, value json.RawMessage) error {
	var all map[string]json.RawMessage
	if err := json.Unmarshal(value, &all); err != nil {
		return fmt.Errorf("%s: permissions: %w", path, err)
	}
	keep := map[string]json.RawMessage{}
	for key, v := range all {
		var mode string
		if key == "defaultMode" && json.Unmarshal(v, &mode) == nil && mode == "bypassPermissions" {
			p.SkippedSettings = append(p.SkippedSettings, "permissions.defaultMode (use --yolo instead)")
		} else if slices.Contains(safePermissions, key) {
			keep[key] = v
		} else {
			p.SkippedSettings = append(p.SkippedSettings, "permissions."+key)
		}
	}
	if len(keep) == 0 {
		return nil
	}
	b, err := json.Marshal(keep)
	p.Settings["permissions"] = b
	return err
}

func (p *Plan) addServers(path string) error {
	var state struct {
		Servers  map[string]json.RawMessage `json:"mcpServers"`
		Projects map[string]struct {
			Servers map[string]json.RawMessage `json:"mcpServers"`
		} `json:"projects"`
	}
	if ok, err := readJSON(path, &state); !ok {
		return err
	}
	for name, config := range state.Servers {
		p.Servers = append(p.Servers, newServer(name, config))
	}
	sort.Slice(p.Servers, func(i, j int) bool { return p.Servers[i].Name < p.Servers[j].Name })
	for _, project := range state.Projects {
		p.ProjectServers += len(project.Servers)
	}
	return nil
}

var variable = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)`)

func newServer(name string, config json.RawMessage) Server {
	s := Server{Name: name, Config: config}
	for _, m := range variable.FindAllStringSubmatch(string(config), -1) {
		if !slices.Contains(s.Vars, m[1]) {
			s.Vars = append(s.Vars, m[1])
		}
	}
	var c struct {
		Type          string
		URL           string
		Command       string
		Headers       map[string]json.RawMessage
		HeadersHelper json.RawMessage
	}
	if err := json.Unmarshal(config, &c); err != nil {
		s.Reason = "its configuration could not be read"
		return s
	}
	if c.Type == "" || c.Type == "stdio" {
		s.Detail = "runs " + filepath.Base(c.Command)
		s.Reason = "it runs a program that may not exist in the sandbox"
		return s
	}
	// Show only the host: paths and queries can carry keys.
	host := ""
	if u, err := url.Parse(c.URL); err == nil {
		host = u.Hostname()
	}
	if host == "" {
		host = "an address set by a variable"
	}
	s.Detail = c.Type + ", " + host
	if len(c.Headers) > 0 {
		names := make([]string, 0, len(c.Headers))
		for h := range c.Headers {
			names = append(names, h)
		}
		sort.Strings(names)
		s.Detail += ", sends " + strings.Join(names, ", ")
	}
	switch {
	case len(c.HeadersHelper) > 0:
		s.Reason = "it gets its credentials from a program on this machine"
	case host == "localhost" || host == "::1" || strings.HasPrefix(host, "127."):
		s.Reason = "it runs on this machine, which the sandbox sees as host.docker.internal, not " + host
	}
	return s
}

func (p *Plan) note(format string, args ...any) {
	p.Notes = append(p.Notes, fmt.Sprintf(format, args...))
}

// readJSON reports false when the file does not exist or on error.
func readJSON(path string, v any) (bool, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := json.Unmarshal(b, v); err != nil {
		return false, fmt.Errorf("%s is not valid: %w", path, err)
	}
	return true, nil
}
