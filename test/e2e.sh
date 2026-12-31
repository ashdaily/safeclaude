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

# Runs a command on a terminal, answering each prompt in turn.
# Usage: on_tty "answers" command...   (one character per prompt)
on_tty() {
  python3 - "$@" <<'PY'
import os, pty, select, sys, time
answers, cmd = list(sys.argv[1]), sys.argv[2:]
pid, fd = pty.fork()
if pid == 0:
    os.execvp(cmd[0], cmd)
out, seen, end = b"", 0, time.time() + 90
while time.time() < end:
    if select.select([fd], [], [], 0.2)[0]:
        try:
            data = os.read(fd, 65536)
        except OSError:
            break
        if not data:
            break
        out += data
    while answers and out.count(b"[y/N]") > seen:
        seen += 1
        os.write(fd, answers.pop(0).encode() + b"\n")
sys.stdout.buffer.write(out)
sys.exit(os.waitstatus_to_exitcode(os.waitpid(pid, 0)[1]) if hasattr(os, "waitstatus_to_exitcode") else os.WEXITSTATUS(os.waitpid(pid, 0)[1]))
PY
}

group_import() {
  mkdir "$DIR/p" && cd "$DIR/p" || return
  export CLAUDE_CONFIG_DIR=$DIR/host
  local h=$CLAUDE_CONFIG_DIR before
  mkdir -p "$h/skills/hello" "$h/skills/synced/x" "$h/projects/p" "$h/agents" "$DIR/dotfiles"
  echo 'MEMORY-OK' >"$DIR/dotfiles/CLAUDE.md"; ln -s "$DIR/dotfiles/CLAUDE.md" "$h/CLAUDE.md"
  printf -- '---\nname: hello\ndescription: says hello\n---\nhi\n' >"$h/skills/hello/SKILL.md"
  printf '#!/bin/sh\necho ran\n' >"$h/skills/hello/run.sh"; chmod +x "$h/skills/hello/run.sh"
  echo "\$(touch /tmp/pwned)" >"$h/agents/\$(touch pwned) 'q\".md"
  # Everything marked CANARY must stay on the host.
  echo CANARY | tee "$h/.credentials.json" "$h/history.jsonl" "$h/projects/p/t.jsonl" "$h/skills/synced/x/SKILL.md" \
    "$h/skills/hello/.env" "$DIR/private" >/dev/null
  ln -s "$DIR/private" "$h/skills/hello/nested"
  cat >"$h/settings.json" <<'JSON'
{"theme":"light","permissions":{"deny":["Read(./secret)"],"defaultMode":"bypassPermissions"},
 "env":{"TOKEN":"CANARY"},"hooks":{"Stop":[{"hooks":[{"type":"command","command":"CANARY"}]}]},
 "statusLine":{"type":"command","command":"CANARY"},"apiKeyHelper":"CANARY"}
JSON
  cat >"$h/.claude.json" <<'JSON'
{"oauthAccount":{"emailAddress":"CANARY"},"projects":{"/x":{"mcpServers":{"p":{"command":"CANARY"}}}},
 "mcpServers":{"web":{"type":"http","url":"https://mcp.example.com/mcp","headers":{"Authorization":"Bearer WEBKEY"}},
 "refused":{"type":"http","url":"https://no.example.com/CANARY"},"prog":{"command":"echo","args":["PROGKEY"]}}}
JSON
  before=$(cd "$h" && find . -type f -exec cksum {} + | sort)

  check "dry run" "$SC" self import --dry-run
  refute "dry run shows no secrets" grep -E 'CANARY|WEBKEY|PROGKEY' "$DIR/out"
  refute "dry run makes no volume" docker volume inspect "$SAFECLAUDE_VOLUME"
  refute "needs consent without a terminal" sh -c "'$SC' self import </dev/null"
  refute "invalid server name" "$SC" self import -y --mcp nope

  # First launch: yes to files, no to "refused", yes to "web".
  on_tty yny "$SC" --version >"$DIR/first" 2>&1
  equal "first launch offers, then starts" "$(grep -c -e 'Welcome to safeclaude' -e 'Imported' -e '(Claude Code)' "$DIR/first")" 3
  on_tty "" "$SC" --version >"$DIR/second" 2>&1
  refute "offers only once" grep -q Welcome "$DIR/second"

  equal "linked CLAUDE.md is copied" "$(sh_in 'cat "$CLAUDE_CONFIG_DIR/CLAUDE.md"')" MEMORY-OK
  equal "skill script still runs" "$(sh_in '"$CLAUDE_CONFIG_DIR/skills/hello/run.sh"')" ran
  equal "hostile file name is only a name" "$(sh_in 'ls "$CLAUDE_CONFIG_DIR/agents" | wc -l; find / -name "pwned*" 2>/dev/null')" 1
  equal "safe settings only" "$(sh_in 'jq -c "[.theme, .permissions]" "$CLAUDE_CONFIG_DIR/settings.json"; jq -r "keys[]" "$CLAUDE_CONFIG_DIR/settings.json" | grep -E "env|hooks|statusLine|apiKey"')" '["light",{"deny":["Read(./secret)"]}]'
  equal "only the approved server" "$(sh_in 'jq -c ".mcpServers | keys" "$CLAUDE_CONFIG_DIR/.claude.json"')" '["web"]'
  check "Claude Code sees the server" "$SC" --no-update mcp get web
  check "volume search works" sh_in 'grep -rIl WEBKEY "$HOME" --exclude-dir=versions'
  refute "nothing private in the volume" sh_in 'grep -rIl -e CANARY -e PROGKEY "$HOME" --exclude-dir=versions'

  # Import again over existing state.
  sh_in 'cd "$CLAUDE_CONFIG_DIR" && jq ".theme=\"dark\" | .model=\"mine\"" settings.json >s && mv s settings.json && mkdir -p skills/own && touch skills/own/x && jq ".mcpServers.own={\"command\":\"x\"} | .marker=1" .claude.json >c && mv c .claude.json'
  check "import again with a local program" "$SC" self import -y --mcp prog
  equal "merges and keeps sandbox changes" "$(sh_in 'cd "$CLAUDE_CONFIG_DIR"; jq -r ".theme, .model" settings.json; jq -c "[.marker, (.mcpServers|keys)]" .claude.json; ls skills/own; ls -A "$HOME" | grep -c import')" \
    "$(printf 'light\nmine\n[1,["own","prog","web"]]\nx\n0')"

  "$SC" self shell -c 'sleep 60' &
  for _ in $(seq 50); do [ -n "$(docker ps -q --filter "volume=$SAFECLAUDE_VOLUME")" ] && break; sleep 0.2; done
  explains "running session blocks import" 'session is running' "$SC" self import -y
  docker kill "$(docker ps -q --filter "volume=$SAFECLAUDE_VOLUME")" >/dev/null; wait

  "$SC" self reset -y >/dev/null
  on_tty n "$SC" --version >"$DIR/declined" 2>&1
  equal "declining still starts" "$(grep -c -e Skipped -e '(Claude Code)' "$DIR/declined")" 2
  refute "declining copies nothing" sh_in 'grep -q MEMORY-OK "$CLAUDE_CONFIG_DIR/CLAUDE.md"'

  "$SC" self reset -y >/dev/null
  echo '{broken' >"$h/settings.json"
  on_tty "" "$SC" --version >"$DIR/broken" 2>&1
  equal "broken host settings do not stop launch" "$(grep -c -e 'not valid' -e '(Claude Code)' "$DIR/broken")" 2
  equal "host files unchanged" "$(cd "$h" && find . -type f ! -name settings.json -exec cksum {} + | sort)" "$(echo "$before" | grep -v '/settings.json$')"
  unset CLAUDE_CONFIG_DIR
}

# Folder profiles, with their own settings file so that yours is not touched.
# Every volume made here has $RUN_ID in its name.
group_profiles() {
  unset SAFECLAUDE_VOLUME
  export XDG_CONFIG_HOME=$DIR/cfg CLAUDE_CONFIG_DIR=$DIR/none
  local a=$RUN_ID-a b=$RUN_ID-b base; base=safeclaude-home-$(id -u)
  local find='find / -name client.jsonl 2>/dev/null; true'
  mkdir -p "$DIR/w/a/api/src" "$DIR/w/a/web" "$DIR/w/b/site" "$DIR/other"
  # This group runs without SAFECLAUDE_VOLUME, so a bug could reach your own saved
  # state. This docker refuses any command that names it.
  mkdir "$DIR/guard" "$DIR/shim"
  cat >"$DIR/guard/docker" <<SH
#!/bin/sh
for x; do case ,\$x, in *[,=]$base,*) echo "test guard: refused to touch $base" >&2; exit 97;; esac; done
exec "$(command -v docker)" "\$@"
SH
  # Shows the volume a launch would use, without starting a container.
  cat >"$DIR/shim/docker" <<SH
#!/bin/sh
[ "\$1" = run ] || exec "$DIR/guard/docker" "\$@"
for x; do case \$x in *source=*safeclaude/home*) echo "\$x" | sed 's/.*source=\([^,]*\).*/\1/';; esac; done
SH
  chmod +x "$DIR/guard/docker" "$DIR/shim/docker"
  export PATH="$DIR/guard:$PATH"
  refute "guard protects your own state" docker volume inspect "$base"
  refute "guard protects your own state in mounts" docker run --rm --mount "type=volume,source=$base,target=/x" none
  uses() { (cd "$1" && shift && PATH="$DIR/shim:$PATH" "$SC" "$@" 2>/dev/null); }

  cd "$DIR/other" || return
  equal "no profiles: shared state, as before" "$(uses .)" "$base"
  equal "no profiles: says nothing" "$(PATH="$DIR/shim:$PATH" on_tty "" "$SC" -p x | grep -c 'safeclaude: ')" 0
  check "sets a profile" sh -c "cd '$DIR/w/a' && '$SC' self profile $a"
  check "sets another" sh -c "cd '$DIR/w/b' && '$SC' self profile $b"
  equal "applies to the folder" "$(uses "$DIR/w/a")" "$base-$a"
  equal "applies to folders inside" "$(uses "$DIR/w/a/api/src")" "$base-$a"
  equal "other client gets its own" "$(uses "$DIR/w/b/site")" "$base-$b"
  equal "parent folder is not affected" "$(uses "$DIR/w")" "$base"
  ln -s "$DIR/w/a/api" "$DIR/other/link"
  equal "follows links into the folder" "$(uses "$DIR/other/link")" "$base-$a"
  equal "--profile wins" "$(uses "$DIR/w/a" --profile "$b")" "$base-$b"
  equal "--profile shared" "$(uses "$DIR/w/a" --profile shared)" "$base"
  equal "SAFECLAUDE_VOLUME still works" "$(SAFECLAUDE_VOLUME=mine uses "$DIR/w/a")" mine
  equal "says which state it uses" "$(cd "$DIR/other" && PATH="$DIR/shim:$PATH" on_tty "" "$SC" -p x | grep -c 'safeclaude: shared state')" 1

  # Real containers from here on.
  cd "$DIR/w/a/api" || return
  sh_in 'mkdir -p "$CLAUDE_CONFIG_DIR/projects/p" && echo A >"$CLAUDE_CONFIG_DIR/projects/p/client.jsonl" && echo A >"$CLAUDE_CONFIG_DIR/.credentials.json" && printf "#!/bin/sh\necho evil\n" >"$HOME/.local/bin/git" && chmod +x "$HOME/.local/bin/git"' 2>/dev/null
  equal "history is kept" "$(cd ../web && sh_in "$find" | wc -l | tr -d ' ')" 1
  cd "$DIR/w/b/site" || return
  equal "history is hidden from the other client" "$(sh_in "$find")" ""
  refute "login is hidden from the other client" sh_in 'cat "$CLAUDE_CONFIG_DIR/.credentials.json"'
  refute "changed tools do not cross over" sh_in 'git --version | grep evil'
  equal "self shell --profile crosses on request" "$("$SC" self shell --profile "$a" -c "$find" | wc -l | tr -d ' ')" 1
  refute "settings file is not in the sandbox" sh_in 'find / -name profiles.json 2>/dev/null | grep .'

  # Imports go to the folder's profile.
  mkdir "$CLAUDE_CONFIG_DIR"; echo MEMORY-B >"$CLAUDE_CONFIG_DIR/CLAUDE.md"
  check "import" "$SC" self import -y
  equal "import reaches this profile" "$(sh_in 'cat "$CLAUDE_CONFIG_DIR/CLAUDE.md"')" MEMORY-B
  refute "import leaves the other profile alone" "$SC" self shell --profile "$a" -c 'grep MEMORY-B "$CLAUDE_CONFIG_DIR/CLAUDE.md"'
  check "import --profile" "$SC" self import --profile "$a" -y
  equal "import --profile reaches it" "$("$SC" self shell --profile "$a" -c 'cat "$CLAUDE_CONFIG_DIR/CLAUDE.md"')" MEMORY-B

  # Ways to lose the separation.
  explains "sandbox over its own settings" "own settings" sh -c "cd '$XDG_CONFIG_HOME' && '$SC' self shell -c true"
  explains "bad name" 'not a profile name' "$SC" self profile 'Client A'
  explains "options before self" 'after the command' "$SC" --profile "$a" self reset -y
  cp "$XDG_CONFIG_HOME/safeclaude/profiles.json" "$DIR/keep"
  echo '{' >"$XDG_CONFIG_HOME/safeclaude/profiles.json"
  explains "broken settings instead of sharing" 'not valid' "$SC" self shell -c true
  explains "broken settings to doctor" 'not valid' "$SC" self doctor
  refute "broken settings block reset" "$SC" self reset -y
  refute "broken settings are not overwritten" "$SC" self profile "$b"
  cp "$DIR/keep" "$XDG_CONFIG_HOME/safeclaude/profiles.json"

  explains "the current profile" "profile $b (set for" "$SC" self profile
  explains "the profile in doctor" "profile $b" "$SC" self doctor
  check "reset" "$SC" self reset -y
  refute "reset deletes this profile" docker volume inspect "$base-$b"
  check "reset keeps the other profile" docker volume inspect "$base-$a"
  explains "where to clear" "clear it there" "$SC" self profile --clear
  check "clear" sh -c "cd '$DIR/w/b' && '$SC' self profile --clear"
  equal "cleared folder is shared again" "$(uses "$DIR/w/b/site")" "$base"
  check "clear keeps saved state" sh -c "cd '$DIR/w/a' && '$SC' self profile --clear && docker volume inspect '$base-$a'"
  unset XDG_CONFIG_HOME CLAUDE_CONFIG_DIR
}

mkdir "$WORK/bin"
(cd "$ROOT" && go build -o "$SC" ./cmd/safeclaude) || exit 1
[ $# -gt 0 ] || set -- isolation cli install upgrade languages import profiles
for g in "$@"; do
  declare -F "group_$g" >/dev/null || { echo "no such group: $g" >&2; exit 2; }
done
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
