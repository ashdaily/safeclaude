package sandbox

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"strings"
)

// Home is the container directory backed by the persistent volume.
const Home = "/safeclaude/home"

// Spec describes one sandbox container.
type Spec struct {
	Project   string // the only host directory made visible; none if empty
	Volume    string
	Image     string
	UID, GID  int
	TTY       bool
	Ports     []int
	Env       []string // names only
	Pinned    []string // directories inside Project that must not be renamed
	ReadOnly  []string // paths inside Project to protect
	NoUpdate  bool
	NoNetwork bool
	Mode      string // "claude" or "shell"
	Args      []string
}

// RunArgs builds the arguments to docker. The project keeps its host path so
// that Claude's per-directory history stays separate for each project.
func RunArgs(s Spec) []string {
	a := []string{
		"run", "--rm", "--init", "--interactive",
		"--label", "safeclaude=1",
		"--cap-drop", "ALL",
		"--security-opt", "no-new-privileges",
		"--pids-limit", "4096",
		"--user", fmt.Sprintf("%d:%d", s.UID, s.GID),
		"--mount", mount("type=volume", "source="+s.Volume, "target="+Home),
	}
	if s.Project != "" {
		a = append(a, "--mount", mount("type=bind", "source="+s.Project, "target="+s.Project), "--workdir", s.Project)
	}
	if s.NoNetwork {
		a = append(a, "--network", "none")
	}
	// A mountpoint cannot be renamed, but its parent can. Mounting .git onto
	// itself stops it being swapped for a copy without the read-only files.
	for _, p := range s.Pinned {
		a = append(a, "--mount", mount("type=bind", "source="+p, "target="+p))
	}
	for _, p := range s.ReadOnly {
		a = append(a, "--mount", mount("type=bind", "source="+p, "target="+p, "readonly"))
	}
	if s.TTY {
		a = append(a, "--tty")
	}
	for _, p := range s.Ports {
		a = append(a, "--publish", fmt.Sprintf("127.0.0.1:%d:%d", p, p))
	}
	for _, e := range s.Env {
		a = append(a, "--env", e)
	}
	if s.NoUpdate {
		a = append(a, "--env", "SAFECLAUDE_NO_UPDATE=1")
	}
	a = append(a, s.Image, s.Mode)
	return append(a, s.Args...)
}

// mount encodes fields the way docker parses --mount: as one CSV record.
func mount(fields ...string) string {
	var b bytes.Buffer
	w := csv.NewWriter(&b)
	_ = w.Write(fields) // writes to a bytes.Buffer cannot fail
	w.Flush()
	return strings.TrimSuffix(b.String(), "\n")
}
