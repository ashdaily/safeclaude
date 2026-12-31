package cli

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/ashdaily/safeclaude/internal/importer"
)

func testPlan() *importer.Plan {
	return &importer.Plan{
		Files: []importer.File{{Dest: "CLAUDE.md"}},
		Items: []importer.Item{{Name: "CLAUDE.md", Files: 1}},
		Servers: []importer.Server{
			{Name: "one", Detail: "http, one.example"},
			{Name: "prog", Reason: "it runs a program"},
			{Name: "two\x1b[2J", Detail: "http, two.example", Vars: []string{"KEY"}},
		},
	}
}

func TestChoose(t *testing.T) {
	tests := []struct {
		name  string
		input string
		o     importOptions
		want  []string
		ok    bool
		err   bool
	}{
		{name: "declined", input: "n\n"},
		{name: "end of input means no", input: ""},
		{name: "enter means no", input: "\n"},
		{name: "files only", input: "y\nn\nn\n", ok: true},
		{name: "one server", input: "y\nyes\nn\n", ok: true, want: []string{"one"}},
		{name: "yes never includes servers", o: importOptions{Yes: true}, ok: true},
		{name: "yes with named server", o: importOptions{Yes: true, Servers: []string{"prog", "prog"}}, ok: true, want: []string{"prog"}},
		{name: "named server is not asked about", input: "y\nn\n", o: importOptions{Servers: []string{"one"}}, ok: true, want: []string{"one"}},
		{name: "unknown server", o: importOptions{Yes: true, Servers: []string{"nope"}}, err: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			servers, ok, err := choose(strings.NewReader(tt.input), &out, testPlan(), tt.o)
			var names []string
			for _, s := range servers {
				names = append(names, s.Name)
			}
			if (err != nil) != tt.err || ok != tt.ok || !slices.Equal(names, tt.want) {
				t.Errorf("got %q, %v, %v; want %q, %v", names, ok, err, tt.want, tt.ok)
			}
			if strings.Contains(out.String(), "\x1b") {
				t.Error("control characters reached the terminal")
			}
		})
	}
}

func TestAskLeavesLaterInput(t *testing.T) {
	in := strings.NewReader("y\nhello claude")
	if !ask(in, &bytes.Buffer{}, "?") {
		t.Error("answer not read")
	}
	if in.Len() != len("hello claude") {
		t.Errorf("%d bytes left", in.Len())
	}
}

func TestParseImportArgs(t *testing.T) {
	o, err := parseImportArgs([]string{"-y", "--mcp", "a", "--mcp=b", "--dry-run"})
	if err != nil || !o.Yes || !o.DryRun || !slices.Equal(o.Servers, []string{"a", "b"}) {
		t.Errorf("%+v, %v", o, err)
	}
	for _, bad := range [][]string{{"--mcp"}, {"--all"}, {"x"}} {
		if _, err := parseImportArgs(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestDockerEnv(t *testing.T) {
	if got := dockerEnv([]string{"A=1"}); !slices.Contains(got, "DOCKER_CLI_HINTS=false") {
		t.Error(got)
	}
	if got := dockerEnv([]string{"DOCKER_CLI_HINTS=true"}); len(got) != 1 {
		t.Error("overrode the user's setting")
	}
}
