package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sort"
	"strings"

	"golang.org/x/term"

	"github.com/ashdaily/safeclaude/internal/importer"
	"github.com/ashdaily/safeclaude/internal/sandbox"
)

type importOptions struct {
	Yes     bool
	DryRun  bool
	Servers []string
	Profile string
}

func parseImportArgs(args []string) (importOptions, error) {
	var o importOptions
	for i := 0; i < len(args); i++ {
		if used, err := takeProfile(args[i:], &o.Profile); err != nil {
			return o, err
		} else if used > 0 {
			i += used - 1
			continue
		}
		name, value, hasValue := strings.Cut(args[i], "=")
		switch {
		case args[i] == "-y", args[i] == "--yes":
			o.Yes = true
		case args[i] == "--dry-run":
			o.DryRun = true
		case name == "--mcp":
			if !hasValue {
				if i++; i == len(args) {
					return o, errors.New("--mcp needs a server name")
				}
				value = args[i]
			}
			o.Servers = append(o.Servers, value)
		default:
			return o, fmt.Errorf("self import: unknown argument %q", args[i])
		}
	}
	return o, nil
}

func loadPlan() (*importer.Plan, error) {
	dir, state, err := importer.Locate()
	if err != nil {
		return nil, err
	}
	return importer.NewPlan(dir, state)
}

func importCommand(version string, args []string) error {
	o, err := parseImportArgs(args)
	if err != nil {
		return err
	}
	st, err := currentState(o.Profile)
	if err != nil {
		return err
	}
	plan, err := loadPlan()
	if err != nil {
		return err
	}
	if plan.Empty() {
		fmt.Println("There is no Claude Code configuration to import.")
		return nil
	}
	if o.DryRun {
		describe(os.Stdout, plan)
		fmt.Println("\nDry run: nothing was copied.")
		return nil
	}
	if !o.Yes && !term.IsTerminal(int(os.Stdin.Fd())) {
		return errors.New("self import asks before copying; run it in a terminal, or pass -y")
	}
	docker, err := sandbox.FindDocker()
	if err != nil {
		return err
	}
	if !st.Quiet {
		fmt.Printf("Importing into %s (%s).\n", st, st.source())
	}
	describe(os.Stdout, plan)
	servers, ok, err := choose(os.Stdin, os.Stdout, plan, o)
	if err != nil {
		return err
	}
	if !ok {
		fmt.Println("Nothing was copied.")
		return nil
	}
	return runImport(version, Options{}, docker, st, plan, servers)
}

// offerImport proposes an import the first time safeclaude runs. Problems are
// reported but never stop the launch.
func offerImport(version string, o Options, docker sandbox.Docker, st state) {
	if st.exists(docker) {
		return
	}
	plan, err := loadPlan()
	if err != nil {
		fmt.Fprintln(os.Stderr, "safeclaude: warning: could not read your Claude Code settings:", err)
		return
	}
	if plan.Empty() {
		return
	}
	fmt.Println("Welcome to safeclaude. It can copy your Claude Code setup into the sandbox.")
	describe(os.Stdout, plan)
	servers, ok, err := choose(os.Stdin, os.Stdout, plan, importOptions{})
	if err == nil && ok {
		err = runImport(version, o, docker, st, plan, servers)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "safeclaude: warning: nothing was imported:", err)
	} else if !ok {
		fmt.Println("Skipped. You can do this later with: safeclaude self import" + st.args())
	}
}

// describe lists what an import would do. It never prints secret values.
func describe(w io.Writer, p *importer.Plan) {
	if len(p.Files)+len(p.Settings) > 0 {
		fmt.Fprintln(w, "\nWill copy:")
	}
	for _, it := range p.Items {
		files := "1 file"
		if it.Files != 1 {
			files = fmt.Sprintf("%d files", it.Files)
		}
		fmt.Fprintf(w, "  %s (%s)\n", it.Name, files)
		for _, l := range it.Links {
			fmt.Fprintf(w, "    linked from %s\n", printable(l))
		}
	}
	if len(p.Settings) > 0 {
		keys := make([]string, 0, len(p.Settings))
		for k := range p.Settings {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		fmt.Fprintf(w, "  settings: %s\n", strings.Join(keys, ", "))
	}

	var asked, left []importer.Server
	for _, s := range p.Servers {
		if s.Reason == "" {
			asked = append(asked, s)
		} else {
			left = append(left, s)
		}
	}
	if len(asked) > 0 {
		fmt.Fprintln(w, "\nMCP servers, copied only if you agree to each one:")
		for _, s := range asked {
			fmt.Fprintf(w, "  %s (%s)\n", printable(s.Name), printable(s.Detail))
		}
	}

	fmt.Fprintln(w, "\nWill not copy:")
	fmt.Fprintln(w, "  your login, session history and plugins")
	if len(p.SkippedSettings) > 0 {
		fmt.Fprintf(w, "  settings that run commands, may hold secrets or are not recognised: %s\n", printable(strings.Join(p.SkippedSettings, ", ")))
	}
	for _, s := range left {
		fmt.Fprintf(w, "  MCP server %s: %s. To copy it anyway, use: safeclaude self import --mcp %s\n", printable(s.Name), s.Reason, printable(s.Name))
	}
	if p.ProjectServers > 0 {
		fmt.Fprintf(w, "  MCP servers added for a single project (%d); add them again from inside the sandbox\n", p.ProjectServers)
	}
	for _, n := range p.Notes {
		fmt.Fprintf(w, "  %s\n", printable(n))
	}
	fmt.Fprintln(w, "\nYour own Claude Code files are only read, never changed. Files and settings with\nthe same name in the sandbox are replaced.")
}

// choose asks for consent and returns the MCP servers to include.
func choose(in io.Reader, out io.Writer, p *importer.Plan, o importOptions) ([]importer.Server, bool, error) {
	var servers []importer.Server
	named := map[string]bool{}
	for _, n := range o.Servers {
		found := false
		for _, s := range p.Servers {
			if s.Name == n {
				found = true
				if !named[n] {
					servers = append(servers, s)
				}
			}
		}
		if !found {
			return nil, false, fmt.Errorf("there is no MCP server named %q in your user settings", n)
		}
		named[n] = true
	}

	hasFiles := len(p.Files)+len(p.Settings) > 0
	if hasFiles && !o.Yes && !ask(in, out, "\nCopy the files and settings listed above?") {
		return nil, false, nil
	}
	if !o.Yes {
		for _, s := range p.Servers {
			if s.Reason != "" || named[s.Name] {
				continue
			}
			if ask(in, out, fmt.Sprintf("Copy MCP server %s, including any keys in its settings? Code in the sandbox could read them.", printable(s.Name))) {
				servers = append(servers, s)
			}
		}
	}
	for _, s := range servers {
		if len(s.Vars) > 0 {
			fmt.Fprintf(out, "Note: %s uses environment variables. Start safeclaude with: --env %s\n", printable(s.Name), strings.Join(s.Vars, " --env "))
		}
	}
	return servers, hasFiles || len(servers) > 0, nil
}

func ask(in io.Reader, out io.Writer, question string) bool {
	fmt.Fprintf(out, "%s [y/N] ", question)
	a := strings.ToLower(strings.TrimSpace(readLine(in)))
	return a == "y" || a == "yes"
}

// readLine reads one byte at a time so that it takes nothing beyond the line:
// Claude Code reads the same terminal next.
func readLine(in io.Reader) string {
	var line []byte
	b := make([]byte, 1)
	for {
		n, err := in.Read(b)
		if n == 1 {
			if b[0] == '\n' {
				return string(line)
			}
			line = append(line, b[0])
		}
		if err != nil {
			return string(line)
		}
	}
}

// printable keeps control characters in names from reaching the terminal.
func printable(s string) string {
	return strings.Map(func(r rune) rune {
		if r < ' ' || r >= 0x7f && r < 0xa0 {
			return '?'
		}
		return r
	}, s)
}

func runImport(version string, o Options, docker sandbox.Docker, st state, p *importer.Plan, servers []importer.Server) error {
	// A running Claude keeps its settings in memory and would write over them.
	out, err := exec.Command(docker.Path, "ps", "-q", "--filter", "volume="+st.Volume).Output()
	if err != nil {
		return errors.New("could not check for running sessions")
	}
	if len(bytes.TrimSpace(out)) > 0 {
		return errors.New("a safeclaude session is running. Exit it, then run: safeclaude self import" + st.args())
	}

	var archive bytes.Buffer
	if err := p.WriteArchive(&archive, servers); err != nil {
		return err
	}
	uid, gid := containerUser(docker)
	cmd := exec.Command(docker.Path, sandbox.RunArgs(sandbox.Spec{
		Volume: st.Volume, Image: imageRef(version, o), UID: uid, GID: gid,
		NoNetwork: true, Mode: "shell", Args: []string{"-c", importer.Script},
	})...)
	cmd.Env = dockerEnv(os.Environ())
	cmd.Stdin = &archive
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("the import failed: %w", err)
	}
	fmt.Printf("Imported %d files, %d settings and %d MCP servers.\n", len(p.Files), len(p.Settings), len(servers))
	return nil
}
