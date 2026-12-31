package cli

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"text/tabwriter"

	"github.com/ashdaily/safeclaude/internal/profile"
	"github.com/ashdaily/safeclaude/internal/sandbox"
)

// state is the saved login, settings and history that a session uses.
type state struct {
	Volume  string
	Profile string // empty when SAFECLAUDE_VOLUME names the volume
	Folder  string // where the profile was set, if a folder chose it
	Flag    bool   // chosen with --profile
	Quiet   bool   // the user has no profiles, so there is nothing to tell apart
}

func profileVolume(name string) string {
	v := fmt.Sprintf("safeclaude-home-%d", os.Getuid())
	if name != profile.Shared {
		v += "-" + name
	}
	return v
}

// findState picks the state for dir: --profile first, then SAFECLAUDE_VOLUME,
// then the closest folder with a profile, then the shared state.
func findState(flag, dir string) (state, error) {
	if flag != "" {
		if err := profile.CheckName(flag); err != nil {
			return state{}, err
		}
		return state{Volume: profileVolume(flag), Profile: flag, Flag: true}, nil
	}
	if v := os.Getenv("SAFECLAUDE_VOLUME"); v != "" {
		return state{Volume: v}, nil
	}
	folders, err := profile.Load()
	if err != nil {
		return state{}, err
	}
	folder, name := folders.Find(dir)
	if folder == "" {
		name = profile.Shared
	}
	return state{Volume: profileVolume(name), Profile: name, Folder: folder, Quiet: len(folders) == 0}, nil
}

// currentState is findState for commands that do not need a valid project.
func currentState(flag string) (state, error) {
	dir, err := sandbox.CurrentDir()
	if err != nil {
		return state{}, err
	}
	return findState(flag, dir)
}

func (s state) String() string {
	switch {
	case s.Profile == "":
		return "volume " + s.Volume
	case s.Profile == profile.Shared:
		return "shared state"
	}
	return "profile " + s.Profile
}

// source explains why this state applies.
func (s state) source() string {
	switch {
	case s.Flag:
		return "from --profile"
	case s.Profile == "":
		return "from SAFECLAUDE_VOLUME"
	case s.Folder != "":
		return "set for " + short(s.Folder)
	}
	return "no profile set for this folder"
}

// args are the arguments that select the same state in another command.
func (s state) args() string {
	if s.Flag {
		return " --profile " + s.Profile
	}
	return ""
}

func (s state) exists(docker sandbox.Docker) bool {
	return exec.Command(docker.Path, "volume", "inspect", s.Volume).Run() == nil
}

// takeProfile reads --profile from the front of args into name and returns how
// many arguments it used.
func takeProfile(args []string, name *string) (int, error) {
	flag, value, hasValue := strings.Cut(args[0], "=")
	if flag != "--profile" {
		return 0, nil
	}
	used := 1
	if !hasValue {
		if len(args) == 1 {
			return 0, errors.New("--profile needs a value")
		}
		value, used = args[1], 2
	}
	if err := profile.CheckName(value); err != nil {
		return 0, fmt.Errorf("--profile: %w", err)
	}
	*name = value
	return used, nil
}

func profileCommand(args []string) error {
	clear, name := false, ""
	for _, a := range args {
		switch {
		case a == "--clear":
			clear = true
		case strings.HasPrefix(a, "-"):
			return fmt.Errorf("self profile: unknown argument %q", a)
		case name != "":
			return errors.New("self profile takes one name")
		default:
			if err := profile.CheckName(a); err != nil {
				return err
			}
			name = a
		}
	}
	if clear && name != "" {
		return errors.New("self profile: give a name or --clear, not both")
	}
	dir, err := sandbox.CurrentDir()
	if err != nil {
		return err
	}
	folders, err := profile.Load()
	if err != nil {
		return err
	}
	folder, current := folders.Find(dir)
	own := folder != "" && sameFolder(folder, dir)

	switch {
	case clear:
		if !own {
			if folder != "" {
				return fmt.Errorf("profile %s was set for %s; clear it there", current, short(folder))
			}
			fmt.Println("No profile is set for this folder.")
			return nil
		}
		delete(folders, folder)
		if err := folders.Save(); err != nil {
			return fmt.Errorf("could not save your profiles: %w", err)
		}
		_, now := folders.Find(dir)
		if now == "" {
			now = profile.Shared
		}
		fmt.Printf("%s now uses %s. Nothing saved in %s was deleted.\n", short(dir), place(now), place(current))
	case name != "":
		if own {
			delete(folders, folder)
		}
		folders[dir] = name
		if err := folders.Save(); err != nil {
			return fmt.Errorf("could not save your profiles: %w", err)
		}
		fmt.Printf("%s and everything inside it now uses %s.\n", short(dir), place(name))
		if folder == "" {
			current = profile.Shared
		}
		if current != name {
			fmt.Printf("Any earlier sessions from here stay in %s.\n", place(current))
		}
	}
	if name != "" || clear {
		if v := os.Getenv("SAFECLAUDE_VOLUME"); v != "" {
			fmt.Fprintln(os.Stderr, "safeclaude: warning: SAFECLAUDE_VOLUME is set and is used instead of folder profiles")
		}
		return nil
	}

	s, err := findState("", dir)
	if err != nil {
		return err
	}
	fmt.Printf("This folder uses %s (%s).\n", s, s.source())
	if len(folders) == 0 {
		fmt.Println("To give it a profile: safeclaude self profile NAME")
		return nil
	}
	paths := make([]string, 0, len(folders))
	for p := range folders {
		paths = append(paths, p)
	}
	sort.Slice(paths, func(i, j int) bool {
		a, b := paths[i], paths[j]
		if folders[a] != folders[b] {
			return folders[a] < folders[b]
		}
		return a < b
	})
	fmt.Println()
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
	for _, p := range paths {
		fmt.Fprintf(w, "  %s\t%s\n", folders[p], short(p))
	}
	return w.Flush()
}

func place(name string) string {
	if name == profile.Shared {
		return "the shared state"
	}
	return "profile " + name
}

func sameFolder(a, b string) bool {
	if a == b {
		return true
	}
	ai, aerr := os.Stat(a)
	bi, berr := os.Stat(b)
	return aerr == nil && berr == nil && os.SameFile(ai, bi)
}

// short writes the home directory as ~ and is safe to print.
func short(path string) string {
	if home, err := os.UserHomeDir(); err == nil {
		if real, err := filepath.EvalSymlinks(home); err == nil {
			home = real
		}
		if path == home {
			return "~"
		}
		if rest, ok := strings.CutPrefix(path, home+"/"); ok {
			path = "~/" + rest
		}
	}
	return printable(path)
}
