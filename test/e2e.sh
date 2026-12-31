#!/usr/bin/env bash
# End-to-end tests against real Docker. Needs the image safeclaude:dev.
# Usage: test/e2e.sh [group...]   Groups run in parallel, each with its own
# temporary directory and Docker volume.
# shellcheck disable=SC2012,SC2015,SC2016,SC2329
set -uo pipefail

ROOT=$(cd "$(dirname "$0")/.." && pwd)
export SAFECLAUDE_IMAGE=${SAFECLAUDE_IMAGE:-safeclaude:dev}
WORK=$(cd "$(mktemp -d)" && pwd -P)
SC=$WORK/bin/safeclaude
RUN_ID=safeclaude-e2e-$$

cleanup() {
  for v in $(docker volume ls -q --filter "name=$RUN_ID"); do docker volume rm -f "$v" >/dev/null; done
  chmod -R u+w "$WORK"; rm -rf "$WORK"
}
trap cleanup EXIT

pass() { echo "ok    $1"; }
fail() { echo "FAIL  $1${2:+: $2}"; FAILED=1; }
check() { local name=$1; shift; if "$@" >"$DIR/out" 2>&1; then pass "$name"; else fail "$name" "$(tail -3 "$DIR/out")"; fi; }
refute() { local name=$1; shift; if "$@" >"$DIR/out" 2>&1; then fail "$name" "$(tail -3 "$DIR/out")"; else pass "$name"; fi; }
equal() { if [ "$2" = "$3" ]; then pass "$1"; else fail "$1" "got '$2', want '$3'"; fi; }
explains() { local out; out=$("${@:3}" 2>&1); case $out in *"$2"*) pass "explains $1";; *) fail "explains $1" "$out";; esac; }
sh_in() { "$SC" self shell -c "$1"; }

group_isolation() {
  local p="$DIR/my, project" id
  mkdir -p "$p" && echo secret >"$DIR/sentinel" && cd "$p" || return
  ln -s ../sentinel link
  git init -q . && rm -rf .git/hooks

  check "sees the project" sh_in 'echo hi > made && test -f made'
  equal "files belong to the host user" "$(ls -ln made | awk '{print $3}')" "$(id -u)"
  equal "keeps the host path" "$(sh_in pwd)" "$p"
  refute "parent files are invisible" sh_in 'cat ../sentinel'
  refute "outward symlink does not resolve" sh_in 'cat link'
  refute "host home is invisible" sh_in "test -e '$HOME'"
  refute "no docker socket" sh_in 'test -e /var/run/docker.sock'
  equal "no capabilities" "$(sh_in 'grep -h ^CapEff /proc/self/status | cut -f2')" 0000000000000000
  equal "no new privileges" "$(sh_in 'grep -h ^NoNewPrivs /proc/self/status | cut -f2')" 1

  check "user has a name" sh_in 'whoami'
  refute ".git/hooks is protected" sh_in 'echo x > .git/hooks/pre-commit'
  refute ".git/config is protected" sh_in 'git config core.pager evil'
  refute ".git cannot be swapped out" sh_in 'mv .git .git2'
  check "git commit works" env GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@example.com GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@example.com \
    "$SC" self shell -c 'git add made && git commit -qm test'
  check "--git-config-rw unlocks" "$SC" self shell --git-config-rw -c 'git config test.key 1'

  "$SC" self shell -c 'sleep 30' &
  for _ in $(seq 50); do
    id=$(docker ps -q --filter "volume=$SAFECLAUDE_VOLUME"); [ -n "$id" ] && break; sleep 0.2
  done
  equal "only expected mounts" \
    "$(docker inspect -f '{{range .Mounts}}{{println .Destination}}{{end}}' "$id" | sort | sed '/^$/d')" \
    "$(printf '%s\n' "$p" "$p/.git" "$p/.git/config" "$p/.git/hooks" /safeclaude/home | sort)"
  docker kill "$id" >/dev/null; wait
  # Docker Desktop write-protects mountpoints on the host during a session.
  check "host can still replace .git afterwards" sh -c 'mv .git .git3 && rm -rf .git3'
}

group_cli() {
  mkdir "$DIR/p" && cd "$DIR/p" || return
  equal "exit code passes through" "$("$SC" self shell -c 'exit 7'; echo $?)" 7
  equal "piped input passes through" "$(echo data | "$SC" self shell -c cat)" data
  equal "--env forwards by name" "$(FOO='a b' "$SC" self shell --env FOO -c 'echo "$FOO"')" "a b"
  equal "other variables stay out" "$(FOO=x "$SC" self shell -c 'echo "${FOO:-none}"')" none
  equal "login shells keep PATH" "$("$SC" self shell -lc 'echo "$PATH"' | cut -d: -f1)" /safeclaude/home/.local/bin
  check "self doctor" "$SC" self doctor
  check "self version" "$SC" self version
  refute "refuses home" sh -c "cd '$HOME' && '$SC' self shell -c true"
  refute "refuses /" sh -c "cd / && '$SC' self shell -c true"
  refute "refuses remote docker" env DOCKER_HOST=tcp://192.0.2.1:2375 "$SC" self shell -c true
  explains "stopped docker" 'not running' env DOCKER_HOST=unix:///nonexistent.sock "$SC" self shell -c true
  explains "missing docker" 'was not found' env PATH=/nonexistent "$SC" self shell
  check "self reset" "$SC" self reset -y
  refute "reset removed the volume" docker volume inspect "$SAFECLAUDE_VOLUME"
}

# A docker that starts containers without a network.
offline() {
  mkdir -p "$DIR/shim"
  printf '#!/bin/sh\nif [ "$1" = run ]; then shift; exec "%s" run --network none "$@"; fi\nexec "%s" "$@"\n' "$(command -v docker)" "$(command -v docker)" >"$DIR/shim/docker"
  chmod +x "$DIR/shim/docker"
  PATH="$DIR/shim:$PATH" "$@"
}

group_install() {
  mkdir "$DIR/p" && cd "$DIR/p" || return
  refute "offline first run fails" offline "$SC" --version
  "$SC" --version >"$DIR/a" 2>"$DIR/a.err" & local a=$!
  "$SC" --version >"$DIR/b" 2>"$DIR/b.err" & local b=$!
  wait "$a" && wait "$b" && pass "two first runs at once" || fail "two first runs at once" "$(tail -3 "$DIR/a.err" "$DIR/b.err")"
  local latest; latest=$(curl -fsSL https://downloads.claude.ai/claude-code-releases/latest)
  equal "installs latest, stdout clean" "$(cat "$DIR/a")" "$latest (Claude Code)"
  equal "second session agrees" "$(cat "$DIR/b")" "$latest (Claude Code)"
  equal "offline uses installed version" "$(offline "$SC" --version 2>/dev/null)" "$latest (Claude Code)"
  check "state stays in the volume" sh_in 'test ! -e "$HOME/.claude.json" && test -d "$CLAUDE_CONFIG_DIR"'
}

group_upgrade() {
  mkdir "$DIR/p" && cd "$DIR/p" || return
  local latest old
  latest=$(curl -fsSL https://downloads.claude.ai/claude-code-releases/latest)
  old=$(curl -fsSL https://downloads.claude.ai/claude-code-releases/stable)
  if [ "$old" = "$latest" ]; then echo "skip  upgrade: stable and latest are both $latest"; return; fi
  check "install $old" sh_in "curl -fsSL https://claude.ai/install.sh | bash -s $old"
  equal "--no-update keeps it" "$("$SC" --no-update --version 2>/dev/null)" "$old (Claude Code)"
  equal "next launch upgrades" "$("$SC" --version 2>"$DIR/err")" "$latest (Claude Code)"
}

group_languages() {
  mkdir "$DIR/p" && cd "$DIR/p" || return
  check "mise installs node, go, java" sh_in 'mise use -g node@22 go@latest java@21'
  echo 'console.log("node")' >a.js
  printf 'package main\nfunc main() { println("go") }\n' >a.go
  echo 'class A { public static void main(String[] a) { System.out.println("java"); } }' >A.java
  # Each runs in a new container, so this also proves toolchains persist.
  equal "node" "$(sh_in 'node a.js')" node
  equal "go" "$(sh_in 'go run a.go 2>&1' | tail -1)" go
  equal "java" "$(sh_in 'java A.java')" java
  equal "python" "$(sh_in 'python3 -c "print(1)"')" 1
}

mkdir "$WORK/bin"
(cd "$ROOT" && go build -o "$SC" ./cmd/safeclaude) || exit 1
[ $# -gt 0 ] || set -- isolation cli install upgrade languages
pids=()
for g in "$@"; do
  mkdir "$WORK/$g"
  (
    FAILED=0 DIR=$WORK/$g
    export SAFECLAUDE_VOLUME=$RUN_ID-$g
    "group_$g"
    exit "$FAILED"
  ) >"$WORK/$g.log" 2>&1 &
  pids+=($!)
done
status=0 i=0
for g in "$@"; do
  wait "${pids[$i]}" || status=1
  echo "== $g"; cat "$WORK/$g.log"
  i=$((i + 1))
done
exit $status
