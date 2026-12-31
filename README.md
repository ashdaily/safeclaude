# safeclaude

Run [Claude Code](https://code.claude.com) in a container that can only see the directory you started it in. Each launch updates Claude Code first.

```sh
cd my-project
safeclaude
```

safeclaude is an unofficial project and is not affiliated with Anthropic.

## Install

You need [Docker](https://docs.docker.com/get-docker/), running locally.

**macOS or Linux with Homebrew**

```sh
brew install ashdaily/tap/safeclaude
```

**Debian, Ubuntu and other Linux**

```sh
curl -fsSL https://ashdaily.github.io/safeclaude/install.sh | sh
```

On Debian and Ubuntu this adds a signed apt repository, so `apt upgrade` keeps safeclaude current. Elsewhere it installs a binary to `~/.local/bin`. On Windows, use it inside WSL.

The first run downloads the container image and Claude Code, then asks you to log in: open the link it shows, then paste the code back into the terminal.

## Use

Arguments go straight to Claude Code:

```sh
safeclaude --continue
safeclaude -p "explain this repo"
```

safeclaude's own flags come first:

| Flag | Effect |
|---|---|
| `--yolo` | Let Claude act without permission prompts |
| `--port N` | Make port N in the container reachable at `127.0.0.1:N`. The server must listen on `0.0.0.0` |
| `--env NAME` | Pass one of your environment variables through |
| `--image REF` | Use another image (or set `SAFECLAUDE_IMAGE`) |
| `--no-update` | Skip the update check |
| `--git-config-rw` | Let Claude change `.git/config` and `.git/hooks` |

| Command | Effect |
|---|---|
| `safeclaude self doctor` | Check your setup |
| `safeclaude self shell` | Open bash in the sandbox |
| `safeclaude self reset` | Delete the saved login, settings, history and toolchains |
| `safeclaude self version` | Show the version and image |

### Languages and tools

The image includes git, Python 3, a C/C++ toolchain and [mise](https://mise.jdx.dev), which Claude uses to install Node, Go, Java, Rust, Ruby and others when a project needs them. They are kept for later sessions.

If you need extra system packages, extend the image:

```dockerfile
FROM ghcr.io/ashdaily/safeclaude:VERSION
RUN apt-get update && apt-get install -y ffmpeg
```

```sh
docker build -t my-safeclaude . && safeclaude --image my-safeclaude
```

## What is protected

- The current directory is the only host folder in the container. safeclaude refuses to run in your home directory, its parents, or system directories.
- The container has no Linux capabilities, no root escalation and no access to Docker. It runs as your user, so file ownership stays correct.
- Only these environment variables are passed, if set: terminal and time zone settings, Anthropic login and model settings, and your git commit name and email. Anything else needs `--env`.
- `.git/config` and `.git/hooks` are read-only, because git on your machine runs commands found there.

## What is not protected

- **Your project files.** Claude can change or delete anything in the directory. Commit or back up first, especially with `--yolo`.
- **Code you run afterwards.** Build scripts, `.husky` hooks, editor tasks and similar files can be edited in the sandbox and would run with your full access on your machine. The git protection covers the common paths, not every way to redirect git (submodule hooks, for example). Review changes before running them.
- **The network.** The container has open internet access and may reach services on your machine and local network. Malicious code in a project could send out its contents or your saved Claude login.
- **Session history between projects.** Login, settings, history and toolchains live in one Docker volume shared by all your projects. A session can read other projects' transcripts and could alter shared settings or tools, but cannot see other projects' files.
- **Container escapes.** Isolation is only as strong as Docker and the kernel it runs on.

## Good to know

- Your SSH keys, git credentials, `~/.claude` settings and MCP servers are not available. To push from inside, run `gh auth login` in `safeclaude self shell`; that login is saved in the shared volume.
- Git does not work inside if you start in a subdirectory of a repository or in a worktree, because its data is outside the directory.
- Dependencies compiled on macOS, such as `node_modules` and virtualenvs, may need reinstalling in the container, and the reverse.
- `--yolo` does not work as root or with rootless Docker, because Claude Code refuses it for root.

## Develop

```sh
docker build -t safeclaude:dev image
go run ./cmd/safeclaude self help
go test ./...
test/e2e.sh                 # needs Docker and internet access
goreleaser release --snapshot --clean && test/packaging.sh dist
```

Development builds use the local `safeclaude:dev` image. Set `SAFECLAUDE_VOLUME` to keep test state separate from your own.

### Release

Pushing a `vX.Y.Z` tag publishes the image, binaries, Homebrew formula and apt repository. It needs:

- the repositories `ashdaily/safeclaude`, with Pages deploying from GitHub Actions, and `ashdaily/homebrew-tap`
- the secret `APT_SIGNING_KEY`: an armored GPG private key without a passphrase
- the secret `TAP_GITHUB_TOKEN`: a token that can write to the tap
- the `safeclaude` container package set to public after the first release
