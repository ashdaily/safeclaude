package sandbox

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
)

// Docker is a usable local Docker installation.
type Docker struct {
	Path     string
	Rootless bool
}

// FindDocker locates docker and checks that a local daemon is reachable.
func FindDocker() (Docker, error) {
	path, err := exec.LookPath("docker")
	if err != nil {
		return Docker{}, errors.New("Docker is required but was not found. Install it from https://docs.docker.com/get-docker/ and try again")
	}
	if path, err = filepath.Abs(path); err != nil {
		return Docker{}, err
	}
	d := Docker{Path: path}

	if out, err := exec.Command(path, "context", "inspect", "--format", "{{.Endpoints.docker.Host}}").Output(); err == nil {
		if host := strings.TrimSpace(string(out)); isRemote(host) {
			return d, fmt.Errorf("Docker is set to use another machine (%s), which cannot see this directory. Switch to a local Docker context, or unset DOCKER_HOST", host)
		}
	}

	var stderr bytes.Buffer
	cmd := exec.Command(path, "info", "--format", "{{json .SecurityOptions}}")
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return d, daemonError(stderr.String())
	}
	d.Rootless = strings.Contains(string(out), "name=rootless")
	return d, nil
}

func isRemote(host string) bool {
	return host != "" && !strings.HasPrefix(host, "unix://")
}

func daemonError(stderr string) error {
	msg := strings.TrimSpace(stderr)
	low := strings.ToLower(msg)
	switch {
	case strings.Contains(low, "permission denied"):
		return errors.New("you do not have permission to use Docker. On Linux, add yourself to the docker group (sudo usermod -aG docker $USER), then log out and back in")
	case strings.Contains(low, "cannot connect"), strings.Contains(low, "failed to connect"), strings.Contains(low, "daemon running"):
		return errors.New("Docker is installed but not running. Start Docker and try again")
	}
	return fmt.Errorf("Docker is not working: %s", msg)
}
