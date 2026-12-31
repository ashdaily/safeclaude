package importer

import (
	"archive/tar"
	"bytes"
	"encoding/json"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func write(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

func link(t *testing.T, target, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
}

func plan(t *testing.T, dir string) *Plan {
	t.Helper()
	p, err := NewPlan(dir, filepath.Join(dir, ".claude.json"))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func dests(p *Plan) []string {
	var d []string
	for _, f := range p.Files {
		d = append(d, f.Dest)
	}
	slices.Sort(d)
	return d
}

func TestFilesAllowlist(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{
		"CLAUDE.md", "agents/a.md", "skills/s/SKILL.md", "skills/s/lib/x.py",
		// none of these may be copied
		"skills/synced/x/SKILL.md", "skills/.hidden/SKILL.md", "skills/s/.env", "skills/s/.env.local",
		"skills/s/.git/config", "skills/s/node_modules/m/i.js", "skills/s/.DS_Store",
		".credentials.json", "history.jsonl", "projects/p/t.jsonl", "plugins/p.json", "settings.local.json", "unknown.md",
	} {
		write(t, filepath.Join(dir, f), "x")
	}
	p := plan(t, dir)
	if want := []string{"CLAUDE.md", "agents/a.md", "skills/s/SKILL.md", "skills/s/lib/x.py"}; !slices.Equal(dests(p), want) {
		t.Errorf("files = %q, want %q", dests(p), want)
	}
	if len(p.Notes) != 2 {
		t.Errorf("notes = %q, want the two .env files", p.Notes)
	}
}

func TestLinks(t *testing.T) {
	dir, dot := t.TempDir(), t.TempDir()
	dot, _ = filepath.EvalSymlinks(dot)
	write(t, filepath.Join(dot, "CLAUDE.md"), "x")
	write(t, filepath.Join(dot, "skill/SKILL.md"), "x")
	write(t, filepath.Join(dot, "secret"), "x")
	link(t, filepath.Join(dot, "secret"), filepath.Join(dot, "skill/nested"))
	link(t, filepath.Join(dot, "CLAUDE.md"), filepath.Join(dir, "CLAUDE.md"))
	link(t, filepath.Join(dot, "skill"), filepath.Join(dir, "skills/mine"))
	link(t, filepath.Dir(dir), filepath.Join(dir, "skills/parent"))
	link(t, dir, filepath.Join(dir, "skills/self"))
	link(t, "/nonexistent", filepath.Join(dir, "agents"))

	p := plan(t, dir)
	if want := []string{"CLAUDE.md", "skills/mine/SKILL.md"}; !slices.Equal(dests(p), want) {
		t.Errorf("files = %q, want %q", dests(p), want)
	}
	if len(p.Notes) != 4 {
		t.Errorf("notes = %q, want nested, parent, self and broken links", p.Notes)
	}
	for _, it := range p.Items {
		if len(it.Links) != 1 || !strings.HasPrefix(it.Links[0], dot) {
			t.Errorf("%s: links = %q", it.Name, it.Links)
		}
	}
}

func TestSizeLimit(t *testing.T) {
	dir := t.TempDir()
	big := filepath.Join(dir, "skills/s/big")
	write(t, big, "")
	if err := os.Truncate(big, maxBytes+1); err != nil {
		t.Fatal(err)
	}
	if _, err := NewPlan(dir, filepath.Join(dir, "none")); err == nil || !strings.Contains(err.Error(), "larger than") {
		t.Errorf("err = %v", err)
	}
}

func TestSettings(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "settings.json"), `{
		"$schema": "x", "model": "opus", "theme": "dark",
		"permissions": {"allow": ["Bash(ls)"], "deny": ["Read(./x)"], "defaultMode": "bypassPermissions", "additionalDirectories": ["/x"]},
		"env": {"TOKEN": "canary"}, "hooks": {"Stop": []}, "statusLine": {"command": "x"},
		"apiKeyHelper": "x", "somethingNew": 1}`)
	p := plan(t, dir)
	if got := slices.Sorted(maps.Keys(p.Settings)); !slices.Equal(got, []string{"model", "permissions", "theme"}) {
		t.Errorf("settings = %q", got)
	}
	var perms map[string]any
	if err := json.Unmarshal(p.Settings["permissions"], &perms); err != nil {
		t.Fatal(err)
	}
	if got := slices.Sorted(maps.Keys(perms)); !slices.Equal(got, []string{"allow", "deny"}) {
		t.Errorf("permissions = %q", got)
	}
	want := []string{"apiKeyHelper", "env.TOKEN", "hooks", "permissions.additionalDirectories",
		"permissions.defaultMode (use --yolo instead)", "somethingNew", "statusLine"}
	if !slices.Equal(p.SkippedSettings, want) {
		t.Errorf("skipped = %q", p.SkippedSettings)
	}
}

func TestInvalidFiles(t *testing.T) {
	for _, name := range []string{"settings.json", ".claude.json"} {
		dir := t.TempDir()
		write(t, filepath.Join(dir, name), `{"a":`)
		if _, err := NewPlan(dir, filepath.Join(dir, ".claude.json")); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	if p := plan(t, filepath.Join(t.TempDir(), "missing")); !p.Empty() {
		t.Error("missing directory should give an empty plan")
	}
}

func TestServers(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, ".claude.json"), `{"oauthAccount": {"x": "canary"}, "mcpServers": {
		"web": {"type": "http", "url": "https://user:canary@mcp.example.com/canary?key=canary", "headers": {"Authorization": "Bearer canary", "X-T": "${TEAM_TOKEN:-canary}"}},
		"helper": {"type": "http", "url": "https://h.example.com", "headersHelper": "/bin/x"},
		"local": {"type": "http", "url": "http://localhost:3000/mcp"},
		"prog": {"command": "/opt/bin/tool", "args": ["--key", "canary"]},
		"odd": 5
	}, "projects": {"/p": {"mcpServers": {"a": {}, "b": {}}}, "/q": {}}}`)
	p := plan(t, dir)
	offered := map[string]bool{}
	for _, s := range p.Servers {
		offered[s.Name] = s.Reason == ""
		if strings.Contains(s.Detail+s.Reason, "canary") {
			t.Errorf("%s shows a secret: %q %q", s.Name, s.Detail, s.Reason)
		}
	}
	if want := map[string]bool{"web": true, "helper": false, "local": false, "prog": false, "odd": false}; !maps.Equal(offered, want) {
		t.Errorf("offered = %v", offered)
	}
	web := p.Servers[slices.IndexFunc(p.Servers, func(s Server) bool { return s.Name == "web" })]
	if web.Detail != "http, mcp.example.com, sends Authorization, X-T" || !slices.Equal(web.Vars, []string{"TEAM_TOKEN"}) {
		t.Errorf("web = %q, %q", web.Detail, web.Vars)
	}
	if p.ProjectServers != 2 {
		t.Errorf("project servers = %d", p.ProjectServers)
	}
}

func TestArchive(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "skills/s/run.sh"), "hi")
	if err := os.Chmod(filepath.Join(dir, "skills/s/run.sh"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "settings.json"), `{"theme":"dark"}`)
	write(t, filepath.Join(dir, ".claude.json"), `{"mcpServers":{"a":{"type":"http","url":"https://a"},"b":{"type":"http","url":"https://b"}}}`)
	p := plan(t, dir)
	var b bytes.Buffer
	if err := p.WriteArchive(&b, p.Servers[:1]); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for tr := tar.NewReader(&b); ; {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(tr)
		got[h.Name] = string(data)
		if h.Name == "files/skills/s/run.sh" && h.Mode != 0o700 {
			t.Errorf("mode = %o", h.Mode)
		}
	}
	want := map[string]string{"files/skills/s/run.sh": "hi", "settings.json": `{"theme":"dark"}`, "mcp.json": `{"a":{"type":"http","url":"https://a"}}`}
	if !maps.Equal(got, want) {
		t.Errorf("archive = %v", got)
	}
}
