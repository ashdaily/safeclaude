package cli

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/ashdaily/safeclaude/internal/profile"
)

// Options are safeclaude's own flags. Everything else goes to Claude Code.
type Options struct {
	Yolo        bool
	NoUpdate    bool
	GitConfigRW bool
	Image       string
	Profile     string
	Ports       []int
	Env         []string
}

var envName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// ParseArgs consumes safeclaude's flags from the front of args. It stops at the
// first argument it does not own, or after "--", and returns the remainder
// untouched for Claude Code.
func ParseArgs(args []string) (Options, []string, error) {
	var o Options
	for len(args) > 0 {
		name, value, hasValue := strings.Cut(args[0], "=")
		switch name {
		case "--":
			if hasValue {
				return o, args, nil
			}
			return o, args[1:], nil
		case "--yolo", "--no-update", "--git-config-rw":
			if hasValue {
				return o, nil, fmt.Errorf("%s does not take a value", name)
			}
			switch name {
			case "--yolo":
				o.Yolo = true
			case "--no-update":
				o.NoUpdate = true
			case "--git-config-rw":
				o.GitConfigRW = true
			}
			args = args[1:]
		case "--port", "--env", "--image", "--profile":
			args = args[1:]
			if !hasValue {
				if len(args) == 0 {
					return o, nil, fmt.Errorf("%s needs a value", name)
				}
				value, args = args[0], args[1:]
			}
			switch name {
			case "--port":
				p, err := strconv.Atoi(value)
				if err != nil || p < 1 || p > 65535 {
					return o, nil, fmt.Errorf("--port: %q is not a port number", value)
				}
				o.Ports = append(o.Ports, p)
			case "--env":
				if !envName.MatchString(value) {
					return o, nil, fmt.Errorf("--env takes only a variable name; export the variable first, then pass --env NAME")
				}
				o.Env = append(o.Env, value)
			case "--image":
				if value == "" || strings.HasPrefix(value, "-") {
					return o, nil, fmt.Errorf("--image: %q is not an image reference", value)
				}
				o.Image = value
			case "--profile":
				if err := profile.CheckName(value); err != nil {
					return o, nil, fmt.Errorf("--profile: %w", err)
				}
				o.Profile = value
			}
		default:
			return o, args, nil
		}
	}
	return o, nil, nil
}
