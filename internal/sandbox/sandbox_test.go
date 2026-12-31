package sandbox

import (
	"encoding/csv"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestCheckProject(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(root, "home")
	project := filepath.Join(home, "project")
	if err := os.MkdirAll(project, 0o755); err != nil {
		t.Fatal(err)
	}
	for dir, ok := range map[string]bool{
		project: true, home: false, root: false,
		"/": false, "/tmp": false, "/etc/ssh": false, "/dev/shm": false, "/safeclaude/home": false,
	} {
		if err := checkProject(dir, home); (err == nil) != ok {
			t.Errorf("checkProject(%q) = %v, want ok %v", dir, err, ok)
		}
	}
	link := filepath.Join(root, "homelink")
	if err := os.Symlink(home, link); err != nil {
		t.Fatal(err)
	}
	if checkProject(home, link) == nil {
		t.Error("home reached through a symlink was accepted")
	}
}

func TestRunArgs(t *testing.T) {
	s := Spec{Project: "/p/a", Volume: "v", Image: "img", UID: 501, GID: 20, Mode: "claude",
		ReadOnly: []string{"/p/a/.git/hooks"}, Ports: []int{3000}, Env: []string{"TERM"}, Args: []string{"-p", "x y"}}
	args := RunArgs(s)
	joined := strings.Join(args, " ")
	for _, want := range []string{
		"--cap-drop ALL", "--security-opt no-new-privileges", "--user 501:20",
		"type=bind,source=/p/a,target=/p/a", "type=bind,source=/p/a/.git/hooks,target=/p/a/.git/hooks,readonly",
		"--publish 127.0.0.1:3000:3000", "--env TERM", "img claude -p x y",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing %q in %s", want, joined)
		}
	}
	if slices.Contains(args, "--tty") {
		t.Error("unexpected --tty")
	}
	s.TTY = true
	if !slices.Contains(RunArgs(s), "--tty") {
		t.Error("missing --tty")
	}
}

func TestRunArgsWithoutProject(t *testing.T) {
	joined := strings.Join(RunArgs(Spec{Volume: "v", Image: "img", NoNetwork: true, Mode: "shell"}), " ")
	if strings.Contains(joined, "type=bind") || strings.Contains(joined, "--workdir") || !strings.Contains(joined, "--network none") {
		t.Error(joined)
	}
}

func TestMountQuoting(t *testing.T) {
	src := `source=/a, b:"c"`
	got, err := csv.NewReader(strings.NewReader(mount("type=bind", src))).Read()
	if err != nil || len(got) != 2 || got[1] != src {
		t.Errorf("round trip = %q, %v", got, err)
	}
}

func TestInspectGit(t *testing.T) {
	repo := t.TempDir()
	dotgit := filepath.Join(repo, ".git")
	sub := filepath.Join(repo, "sub")
	for _, d := range []string{dotgit, sub} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	config := filepath.Join(dotgit, "config")
	if err := os.WriteFile(config, nil, 0o644); err != nil {
		t.Fatal(err)
	}

	g, err := InspectGit(repo, true)
	if err != nil || !slices.Equal(g.Pin, []string{dotgit}) || !slices.Equal(g.Protect, []string{filepath.Join(dotgit, "hooks"), config}) || len(g.Warnings) != 0 {
		t.Errorf("repo root: %+v, %v", g, err)
	}
	if g, _ = InspectGit(repo, false); len(g.Protect)+len(g.Pin) != 0 {
		t.Errorf("unprotected: %+v", g)
	}
	if g, _ = InspectGit(sub, true); len(g.Warnings) != 1 {
		t.Errorf("subdirectory: %+v", g)
	}

	// A symlinked config must never be mounted: docker would follow it.
	outside := filepath.Join(t.TempDir(), "outside")
	if err := os.WriteFile(outside, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(config); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, config); err != nil {
		t.Fatal(err)
	}
	if g, _ = InspectGit(repo, true); slices.Contains(g.Protect, config) || len(g.Warnings) != 1 {
		t.Errorf("symlinked config: %+v", g)
	}

	worktree := t.TempDir()
	if err := os.WriteFile(filepath.Join(worktree, ".git"), []byte("gitdir: /x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if g, _ = InspectGit(worktree, true); len(g.Warnings) != 1 || len(g.Protect) != 0 {
		t.Errorf("worktree: %+v", g)
	}
}

func TestDockerErrors(t *testing.T) {
	for in, want := range map[string]string{
		"permission denied while trying to connect to the Docker daemon socket":           "permission",
		"Cannot connect to the Docker daemon at unix:///x. Is the docker daemon running?": "not running",
		"failed to connect to the docker API at unix:///x":                                "not running",
		"boom": "boom",
	} {
		if got := daemonError(in).Error(); !strings.Contains(got, want) {
			t.Errorf("daemonError(%q) = %q", in, got)
		}
	}
	if isRemote("unix:///var/run/docker.sock") || !isRemote("ssh://box") || !isRemote("tcp://10.0.0.1:2375") {
		t.Error("isRemote")
	}
}
