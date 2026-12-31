package profile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// setup returns a resolved temporary directory and points the settings into it.
func setup(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", filepath.Join(dir, "home"))
	t.Setenv("XDG_CONFIG_HOME", "")
	mkdir(t, dir, "home")
	return dir
}

func mkdir(t *testing.T, parts ...string) string {
	t.Helper()
	p := filepath.Join(parts...)
	if err := os.MkdirAll(p, 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestCheckName(t *testing.T) {
	for _, n := range []string{"a", "client-a", "42", Shared, strings.Repeat("a", 40)} {
		if err := CheckName(n); err != nil {
			t.Error(err)
		}
	}
	for _, n := range []string{"", "-a", "A", "a b", "a/b", "../a", "a,b", "a.b", "a\n", "é", strings.Repeat("a", 41)} {
		if CheckName(n) == nil {
			t.Errorf("accepted %q", n)
		}
	}
}

func TestSaveAndLoad(t *testing.T) {
	dir := setup(t)
	if f, err := Load(); err != nil || len(f) != 0 {
		t.Fatalf("no file: %v, %v", f, err)
	}
	if err := (Folders{"/w/a, b": "a"}).Save(); err != nil {
		t.Fatal(err)
	}
	if f, err := Load(); err != nil || f["/w/a, b"] != "a" || len(f) != 1 {
		t.Fatalf("got %v, %v", f, err)
	}
	file := filepath.Join(dir, "home/.config/safeclaude/profiles.json")
	if info, err := os.Stat(file); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("%v, %v", info, err)
	}

	// A linked file stays a link, and nothing is left behind.
	target := filepath.Join(mkdir(t, dir, "dotfiles"), "p.json")
	if err := os.Rename(file, target); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, file); err != nil {
		t.Fatal(err)
	}
	if err := (Folders{"/w/b": "b"}).Save(); err != nil {
		t.Fatal(err)
	}
	if info, _ := os.Lstat(file); info.Mode()&os.ModeSymlink == 0 {
		t.Error("the link was replaced")
	}
	if e, _ := os.ReadDir(filepath.Dir(target)); len(e) != 1 {
		t.Errorf("left behind: %v", e)
	}
	if err := os.Remove(target); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(); err == nil {
		t.Error("a broken link was taken for no profiles")
	}
}

func TestLoadRefusesBadFiles(t *testing.T) {
	dir := setup(t)
	file := filepath.Join(mkdir(t, dir, "home/.config/safeclaude"), "profiles.json")
	for _, s := range []string{"", "{", "[]", `{"/a":1}`, `{"~/a":"a"}`, `{"a":"a"}`, `{"/a":"A"}`, `{"/a":""}`, `{"/a":"a"} x`} {
		if err := os.WriteFile(file, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
		if f, err := Load(); err == nil {
			t.Errorf("accepted %q as %v", s, f)
		}
	}
	os.Remove(file)
	mkdir(t, file)
	if _, err := Load(); err == nil {
		t.Error("accepted a directory")
	}
}

func TestFind(t *testing.T) {
	dir := setup(t)
	a, inner := mkdir(t, dir, "w/client-a"), mkdir(t, dir, "w/client-a/api/src")
	sibling := mkdir(t, dir, "w/client-ab")
	f := Folders{a: "a", filepath.Join(a, "api"): "api", filepath.Join(dir, "gone"): "gone"}
	for _, c := range []struct{ dir, folder, name string }{
		{a, a, "a"},
		{mkdir(t, a, "web"), a, "a"},
		{inner, filepath.Join(a, "api"), "api"},
		{sibling, "", ""},
		{filepath.Dir(a), "", ""},
	} {
		if folder, name := f.Find(c.dir); folder != c.folder || name != c.name {
			t.Errorf("Find(%s) = %q, %q", c.dir, folder, name)
		}
	}

	upper := filepath.Join(dir, "W/CLIENT-A/web")
	if _, err := os.Stat(upper); err == nil { // The disk ignores case.
		if _, name := f.Find(upper); name != "a" {
			t.Errorf("different case found %q", name)
		}
	}
}

func TestCheckHidden(t *testing.T) {
	dir := setup(t)
	home := filepath.Join(dir, "home")
	project := mkdir(t, home, "project")
	refused := func(p string) {
		t.Helper()
		if CheckHidden(p) == nil {
			t.Errorf("%s was allowed", p)
		}
	}
	allowed := func(p string) {
		t.Helper()
		if err := CheckHidden(p); err != nil {
			t.Error(err)
		}
	}
	allowed(project)
	refused(home)
	refused(mkdir(t, home, ".config")) // Before anything was ever saved.
	allowed(mkdir(t, home, ".config/other"))
	refused(mkdir(t, home, ".config/safeclaude"))

	// Reached through links, both the link and its target are protected.
	dot := mkdir(t, dir, "dotfiles/sc")
	os.Remove(filepath.Join(home, ".config/safeclaude"))
	if err := os.Symlink(dot, filepath.Join(home, ".config/safeclaude")); err != nil {
		t.Fatal(err)
	}
	refused(dot)
	refused(filepath.Dir(dot))
	refused(filepath.Join(home, ".config"))
	allowed(project)

	t.Setenv("XDG_CONFIG_HOME", mkdir(t, project, "cfg"))
	refused(project)
}
