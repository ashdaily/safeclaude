#!/bin/bash
# Installs or updates Claude Code in the persistent home, then starts it.
set -euo pipefail

say() { echo "safeclaude: $*" >&2; }

uid=$(id -u)
if ! getent passwd "$uid" >/dev/null; then
  echo "claude:x:$uid:$(id -g):safeclaude:$HOME:/bin/bash" >>/etc/passwd
fi

claude_bin=$HOME/.local/bin/claude

installed_version() { "$claude_bin" --version 2>/dev/null | cut -d' ' -f1; }

# Runs under the lock. Output goes to stderr so that piped output stays clean.
prepare_claude() {
  if ! installed_version >/dev/null; then
    say "installing Claude Code (first run only)..."
    local script
    script=$(curl -fsSL --connect-timeout 10 https://claude.ai/install.sh) || return 1
    timeout --foreground 900 bash -c "$script" >&2
    return
  fi
  [ -z "${SAFECLAUDE_NO_UPDATE:-}" ] || return 0

  local current latest
  current=$(installed_version)
  if ! latest=$(curl -fsSL --max-time 5 https://downloads.claude.ai/claude-code-releases/latest); then
    say "could not check for updates; using Claude Code $current"
    return 0
  fi
  [ "$latest" != "$current" ] || return 0
  if ! timeout --foreground 600 "$claude_bin" update >&2; then
    say "update failed; using Claude Code $current"
  fi
}

mode=${1:-claude}
[ $# -eq 0 ] || shift

case $mode in
  shell)
    exec bash "$@"
    ;;
  claude)
    # The lock is released when the subshell exits, before Claude starts.
    (
      flock --wait 900 9 || say "another session is still updating; continuing"
      prepare_claude
    ) 9>"$HOME/.safeclaude.lock" || true
    if ! installed_version >/dev/null; then
      say "could not install Claude Code. Check your internet connection and try again."
      exit 1
    fi
    exec "$claude_bin" "$@"
    ;;
  *)
    say "unknown mode: $mode"
    exit 2
    ;;
esac
