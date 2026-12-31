package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/ashdaily/safeclaude/internal/profile"
)

func TestFindState(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "cfg"))
	t.Setenv("SAFECLAUDE_VOLUME", "")
	base := fmt.Sprintf("safeclaude-home-%d", os.Getuid())
	want := func(flag, in, volume string) state {
		t.Helper()
		s, err := findState(flag, in)
		if err != nil || s.Volume != volume {
			t.Errorf("findState(%q, %s) = %+v, %v; want %s", flag, in, s, err, volume)
		}
		return s
	}

	// Without profiles, nothing changes from earlier releases.
	if s := want("", dir, base); !s.Quiet {
		t.Error("announces the state to people without profiles")
	}
	a := filepath.Join(dir, "a")
	if err := (profile.Folders{a: "client-a", filepath.Join(a, "open"): profile.Shared}).Save(); err != nil {
		t.Fatal(err)
	}
	want("", filepath.Join(a, "api"), base+"-client-a")
	want("", filepath.Join(a, "open/x"), base)
	if s := want("", dir, base); s.Quiet {
		t.Error("does not say that the shared state is used")
	}
	want("client-b", a, base+"-client-b")
	want(profile.Shared, a, base)
	t.Setenv("SAFECLAUDE_VOLUME", "mine")
	want("", a, "mine")
	want("client-b", a, base+"-client-b")

	// A broken file must stop the launch, not fall back to the shared state.
	t.Setenv("SAFECLAUDE_VOLUME", "")
	if err := os.WriteFile(filepath.Join(dir, "cfg/safeclaude/profiles.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if s, err := findState("", a); err == nil {
		t.Errorf("used %+v despite a broken file", s)
	}
	if _, err := findState("Bad Name", a); err == nil {
		t.Error("accepted a bad name")
	}
}

func TestSelfAfterOptions(t *testing.T) {
	t.Setenv("PATH", t.TempDir()) // A failure here must not reach Docker.
	for _, args := range [][]string{{"--profile", "a", "self", "reset"}, {"--yolo", "self", "shell"}} {
		if err := run("dev", args); err == nil || err.Error()[:11] != "put options" {
			t.Errorf("%q: %v", args, err)
		}
	}
}
