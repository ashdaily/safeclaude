package cli

import (
	"slices"
	"testing"
)

func TestContainerEnv(t *testing.T) {
	host := []string{"PATH=/bin", "TERM=xterm", "SECRET=s", "FOO=1", "GIT_AUTHOR_NAME=Host"}
	env, names := containerEnv(host, []string{"FOO", "UNSET", "TERM"}, map[string]string{
		"GIT_AUTHOR_NAME": "Config", "GIT_AUTHOR_EMAIL": "a@example.com",
	})
	if want := []string{"TERM", "GIT_AUTHOR_NAME", "GIT_AUTHOR_EMAIL", "FOO"}; !slices.Equal(names, want) {
		t.Errorf("names = %q, want %q", names, want)
	}
	if slices.Contains(env, "GIT_AUTHOR_NAME=Config") {
		t.Error("git config overrode the host environment")
	}
	if !slices.Contains(env, "GIT_AUTHOR_EMAIL=a@example.com") {
		t.Error("git identity default missing")
	}
}

func TestImageRef(t *testing.T) {
	t.Setenv("SAFECLAUDE_IMAGE", "")
	if got := imageRef("1.2.3", Options{}); got != "ghcr.io/ashdaily/safeclaude:1.2.3" {
		t.Error(got)
	}
	t.Setenv("SAFECLAUDE_IMAGE", "env:1")
	if got := imageRef("1.2.3", Options{}); got != "env:1" {
		t.Error(got)
	}
	if got := imageRef("1.2.3", Options{Image: "flag:1"}); got != "flag:1" {
		t.Error(got)
	}
}
