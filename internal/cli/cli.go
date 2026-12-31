// Package cli implements the safeclaude command line.
package cli

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"

	"golang.org/x/term"

	"github.com/ashdaily/safeclaude/internal/sandbox"
)

const imageRepo = "ghcr.io/ashdaily/safeclaude"

const usage = `safeclaude runs Claude Code in a container that can only see the current directory.

Usage:
  safeclaude [safeclaude flags] [claude arguments]
  safeclaude self import|doctor|shell|reset|version|help

safeclaude flags (must come before any claude argument; "--" ends them):
  --yolo            let Claude act without permission prompts
  --port N          publish container port N on 127.0.0.1 (repeatable)
  --env NAME        pass a host environment variable through (repeatable)
  --image REF       use another image (or set SAFECLAUDE_IMAGE)
  --no-update       start without checking for a new Claude Code
  --git-config-rw   let Claude change .git/config and .git/hooks

Commands:
  self import       copy your Claude Code settings, skills and MCP servers into
                    the sandbox, after asking (--dry-run, -y, --mcp NAME)
  self doctor       check that this machine and directory are ready
  self shell        open bash in the sandbox (extra arguments go to bash)
  self reset [-y]   delete the saved login, settings, history and toolchains
  self version      print safeclaude's version and image

Everything else goes to Claude Code, for example:
  safeclaude --continue
  safeclaude -p "explain this repo"
  safeclaude --help
`

// Main runs the CLI and returns the exit code.
func Main(version string, args []string) int {
	if err := run(version, args); err != nil {
		fmt.Fprintln(os.Stderr, "safeclaude:", err)
		return 1
	}
	return 0
}

func run(version string, args []string) error {
	if len(args) > 0 && args[0] == "self" {
		return self(version, args[1:])
	}
	opts, rest, err := ParseArgs(args)
	if err != nil {
		return err
	}
	return launch(version, opts, "claude", rest)
}

func self(version string, args []string) error {
	cmd := "help"
	if len(args) > 0 {
		cmd, args = args[0], args[1:]
	}
	switch cmd {
	case "help", "--help", "-h":
		fmt.Print(usage)
		return nil
	case "version":
		fmt.Printf("safeclaude %s\nimage %s\n", version, imageRef(version, Options{}))
		return nil
	case "doctor":
		return doctor(version)
	case "shell":
		opts, rest, err := ParseArgs(args)
		if err != nil {
			return err
		}
		if opts.Yolo {
			return errors.New("--yolo does not apply to self shell")
		}
		return launch(version, opts, "shell", rest)
	case "import":
		return importCommand(version, args)
	case "reset":
		return reset(args)
	}
	return fmt.Errorf("unknown command %q; see: safeclaude self help", "self "+cmd)
}

func imageRef(version string, o Options) string {
	if o.Image != "" {
		return o.Image
	}
	if v := os.Getenv("SAFECLAUDE_IMAGE"); v != "" {
		return v
	}
	if version == "dev" {
		return "safeclaude:dev"
	}
	return imageRepo + ":" + version
}

func volumeName() string {
	if v := os.Getenv("SAFECLAUDE_VOLUME"); v != "" {
		return v
	}
	return fmt.Sprintf("safeclaude-home-%d", os.Getuid())
}

func launch(version string, o Options, mode string, args []string) error {
	project, err := sandbox.ResolveProject()
	if err != nil {
		return err
	}
	docker, err := sandbox.FindDocker()
	if err != nil {
		return err
	}

	uid, gid := containerUser(docker)
	if o.Yolo && uid == 0 {
		return errors.New("--yolo is unavailable here: Claude Code refuses to skip permission prompts as root (this includes rootless Docker, where you are root inside the container)")
	}

	git, err := sandbox.InspectGit(project, !o.GitConfigRW)
	if err != nil {
		return err
	}
	for _, w := range git.Warnings {
		fmt.Fprintln(os.Stderr, "safeclaude: warning:", w)
	}

	tty := term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stdout.Fd()))
	if tty && mode == "claude" {
		offerImport(version, o, docker)
	}

	env, names := containerEnv(os.Environ(), o.Env, sandbox.GitIdentity(project))
	if o.Yolo {
		args = append([]string{"--dangerously-skip-permissions"}, args...)
	}
	argv := sandbox.RunArgs(sandbox.Spec{
		Project:  project,
		Volume:   volumeName(),
		Image:    imageRef(version, o),
		UID:      uid,
		GID:      gid,
		TTY:      tty,
		Ports:    o.Ports,
		Env:      names,
		Pinned:   git.Pin,
		ReadOnly: git.Protect,
		NoUpdate: o.NoUpdate,
		Mode:     mode,
		Args:     args,
	})
	if err := syscall.Exec(docker.Path, append([]string{"docker"}, argv...), dockerEnv(env)); err != nil {
		return fmt.Errorf("could not start docker: %w", err)
	}
	return nil
}

// containerUser returns the ids that map to the host user inside the container.
func containerUser(docker sandbox.Docker) (uid, gid int) {
	if docker.Rootless {
		// Container root is the unprivileged host user under rootless Docker.
		return 0, 0
	}
	return os.Getuid(), os.Getgid()
}

// dockerEnv turns off the tips that the docker command prints after errors,
// unless the user has chosen a setting.
func dockerEnv(env []string) []string {
	const name = "DOCKER_CLI_HINTS="
	for _, kv := range env {
		if strings.HasPrefix(kv, name) {
			return env
		}
	}
	return append(env, name+"false")
}

// forwarded are the host variables passed to the container when set.
var forwarded = []string{
	"TERM", "COLORTERM", "NO_COLOR", "TZ",
	"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_BASE_URL", "ANTHROPIC_MODEL",
	"CLAUDE_CODE_OAUTH_TOKEN",
	"GIT_AUTHOR_NAME", "GIT_AUTHOR_EMAIL", "GIT_COMMITTER_NAME", "GIT_COMMITTER_EMAIL",
}

// containerEnv returns the environment for the docker process and the names of
// the variables docker should copy into the container. Only names reach the
// command line, so secrets do not show up in process listings. defaults are
// added when the host environment does not already set them.
func containerEnv(host, extra []string, defaults map[string]string) (env, names []string) {
	env = append(env, host...)
	set := map[string]bool{}
	for _, kv := range host {
		k, _, _ := strings.Cut(kv, "=")
		set[k] = true
	}
	for _, k := range forwarded {
		if v := defaults[k]; v != "" && !set[k] {
			env = append(env, k+"="+v)
			set[k] = true
		}
	}
	seen := map[string]bool{}
	for _, k := range append(append([]string{}, forwarded...), extra...) {
		if set[k] && !seen[k] {
			names = append(names, k)
			seen[k] = true
		}
	}
	return env, names
}

func reset(args []string) error {
	yes := false
	for _, a := range args {
		if a != "-y" && a != "--yes" {
			return fmt.Errorf("self reset: unknown argument %q", a)
		}
		yes = true
	}
	docker, err := sandbox.FindDocker()
	if err != nil {
		return err
	}
	vol := volumeName()
	if exec.Command(docker.Path, "volume", "inspect", vol).Run() != nil {
		fmt.Println("Nothing to reset.")
		return nil
	}
	if !yes {
		fmt.Printf("This deletes the Docker volume %s: your safeclaude login, settings,\nsession history for all projects, and installed toolchains. Project files are not touched.\nDelete it? [y/N] ", vol)
		line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		if a := strings.ToLower(strings.TrimSpace(line)); a != "y" && a != "yes" {
			return errors.New("cancelled")
		}
	}
	if out, err := exec.Command(docker.Path, "volume", "rm", vol).CombinedOutput(); err != nil {
		return fmt.Errorf("could not delete the volume (is a safeclaude session still running?): %s", strings.TrimSpace(string(out)))
	}
	fmt.Println("Reset done.")
	return nil
}

func doctor(version string) error {
	failed := false
	report := func(name string, err error, ok string) {
		if err != nil {
			failed = true
			fmt.Printf("FAIL  %s: %v\n", name, err)
			return
		}
		fmt.Printf("ok    %s: %s\n", name, ok)
	}

	project, err := sandbox.ResolveProject()
	report("directory", err, project)

	docker, err := sandbox.FindDocker()
	detail := docker.Path
	if docker.Rootless {
		detail += " (rootless)"
	}
	report("docker", err, detail)

	if err == nil {
		image := imageRef(version, Options{})
		if exec.Command(docker.Path, "image", "inspect", image).Run() == nil {
			report("image", nil, image)
		} else {
			fmt.Printf("note  image: %s will be downloaded on first run\n", image)
		}
		if exec.Command(docker.Path, "volume", "inspect", volumeName()).Run() == nil {
			report("saved state", nil, volumeName())
		} else {
			fmt.Printf("note  saved state: none yet; you will log in on first run\n")
		}
	}
	if failed {
		return errors.New("some checks failed")
	}
	return nil
}
