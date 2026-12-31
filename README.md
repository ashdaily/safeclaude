<div align="center">

# safeclaude

**Claude Code, confined to one directory.**

Run Claude Code in a container that can see your current project and none of your other files.

[![CI](https://github.com/ashdaily/safeclaude/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/ashdaily/safeclaude/actions/workflows/ci.yml) [![Release](https://img.shields.io/github/v/release/ashdaily/safeclaude)](https://github.com/ashdaily/safeclaude/releases/latest) [![License: MIT](https://img.shields.io/github/license/ashdaily/safeclaude)](LICENSE)

[Why](#why-safeclaude) · [Install](#install) · [Usage](#usage) · [Profiles](#profiles) · [Security](#security) · [FAQ](#faq)

<img src="docs/demo.gif" alt="Terminal recording: safeclaude is installed with Homebrew and started in a project called my-app. Asked to read a file one level above the project, Claude replies that the file does not exist inside the sandbox." width="850">

</div>

> **What you just saw:** `private-notes.txt` is a real file, one level above the project. Claude Code's own permission check *allowed* the read. It still failed, because the file does not exist inside the container.

## Why safeclaude

Claude Code normally runs as you, so the commands it runs can reach what you can: SSH keys, cloud credentials, browser data and every other project on your machine.

**Permission rules decide what Claude *should* touch. safeclaude limits what it *can* touch.**

| | `claude` | `safeclaude` |
|:--|:--|:--|
| **Files within reach** | Whatever your account and permission rules allow | The current directory |
| **SSH keys, cloud credential files** | On the same filesystem | Not in the container |
| **Environment variables** | Inherited from your shell | A short list, plus any you name |
| **Outside access stopped by** | Permission checks | Container isolation |

- **Drop-in.** Type `safeclaude` instead of `claude`. The same arguments work.
- **Always current.** Claude Code is updated before each launch.
- **Any language.** Python and C/C++ are built in. Node, Go, Java, Rust, Ruby and more install on demand.
- **Clients kept apart.** Give each client a [profile](#profiles) with its own login and history.
- **Zero setup.** No Dockerfile, no config, nothing added to your project.

## Install

You need [Docker](https://docs.docker.com/get-docker/) running on your machine.

**macOS and Linux, with Homebrew**

```sh
brew install ashdaily/tap/safeclaude
```

**Debian, Ubuntu and other Linux**

```sh
curl -fsSL https://ashdaily.github.io/safeclaude/install.sh | sh
```

<details>
<summary>What the script does, and Windows support</summary>
<br>

On Debian and Ubuntu, it adds a signed apt repository, so `apt upgrade` keeps safeclaude current. On other systems, it installs a checksum-verified binary to `~/.local/bin`. You can [read the script](install.sh) first.

On Windows, run safeclaude inside WSL.

</details>

## Usage

```sh
cd my-project
safeclaude
```

The first launch downloads the container image and Claude Code, then asks you to log in: open the link it shows and paste the code back. Your login is remembered after that.

Already use Claude Code? On first launch, safeclaude offers to copy in your settings, skills and MCP servers. It shows you the list and asks first.

Everything you know from Claude Code still works:

```sh
safeclaude --continue                 # pick up where you left off
safeclaude -p "explain this repo"     # one-off prompt
```

### Options

Put these before any Claude Code arguments.

| Option | What it does |
|:--|:--|
| `--profile NAME` | Uses this [profile](#profiles) for one session |
| `--yolo` | Skips Claude Code's permission checks |
| `--port 3000` | Opens a container port at `127.0.0.1:3000`; the server must listen on `0.0.0.0` |
| `--env NAME` | Shares one of your environment variables |
| `--image REF` | Uses your own image; `SAFECLAUDE_IMAGE` does the same |
| `--no-update` | Skips the update check |
| `--git-config-rw` | Lets Claude change `.git/config` and `.git/hooks` |

### Commands

| Command | What it does |
|:--|:--|
| `safeclaude self import` | Copies your Claude Code setup into the sandbox, after asking |
| `safeclaude self profile` | Shows or sets the [profile](#profiles) for this folder |
| `safeclaude self doctor` | Checks that your machine is ready |
| `safeclaude self shell` | Opens a shell inside the sandbox |
| `safeclaude self reset` | Deletes your saved login, settings, history and toolchains |
| `safeclaude self version` | Shows the version and image |

<details>
<summary><b>Add system packages with a custom image</b></summary>
<br>

Claude installs languages by itself, using [mise](https://mise.jdx.dev), and they are kept between sessions. For system packages, extend the image:

```dockerfile
FROM ghcr.io/ashdaily/safeclaude:0.3.0
RUN apt-get update && apt-get install -y ffmpeg
```

```sh
docker build -t my-safeclaude .
safeclaude --image my-safeclaude
```

</details>

## Profiles

**One laptop, several clients, separate logins and history.**

By default, all your projects share one login and history. A profile gives a folder, and everything inside it, its own.

<div align="center">

<img src="docs/profiles.gif" alt="Terminal recording: the folders acme and globex are each given a profile. The same command, run in a repository of each client, prints only that client's saved session." width="850">

</div>

> **What you just saw:** the same command, run in two repositories. Each one finds only its own client's history, because the other client's is not in the container. The sessions are samples made for the recording.

Set it once per client:

```sh
cd ~/work/acme
safeclaude self profile acme
```

From then on, `safeclaude` picks the right profile in every repository under `~/work/acme`, including ones you add later. It names the profile at each launch, so a mistake is easy to spot.

| Separate for each profile | Still the same |
|:--|:--|
| Claude login | Docker and the container image |
| Session history and transcripts | Open internet access |
| Settings, skills and MCP servers | The [limits](#what-it-does-not) below |
| Installed languages and tools, and logins such as `gh` | |

| Command | What it does |
|:--|:--|
| `safeclaude self profile` | Shows this folder's profile and lists the others |
| `safeclaude self profile NAME` | Sets the profile for this folder and everything inside it |
| `safeclaude self profile --clear` | Goes back to the parent folder's profile or the shared state. Deletes nothing |
| `safeclaude --profile NAME` | Uses another profile for one session. `shared` means the shared state |

<details>
<summary><b>Good to know before you rely on it</b></summary>
<br>

| | |
|:--|:--|
| **Logins** | You log in once per profile. |
| **Earlier sessions** | They stay where they were. Setting a profile does not move or delete them. |
| **Moved folders** | Profiles follow the path. If you rename or move a folder, set its profile again. |
| **Other commands** | `self import`, `self shell` and `self reset` use the folder's profile too, or the one you name with `--profile`. |
| **Where it is saved** | In `~/.config/safeclaude/profiles.json`, outside every sandbox, so Claude cannot switch profiles. safeclaude refuses to run in a folder that contains it. |
| **If that file is damaged** | safeclaude stops with an error instead of falling back to the shared state. |
| **Scripts** | `SAFECLAUDE_VOLUME` names a Docker volume directly, and is used instead of folder profiles. |

</details>

## Security

### What safeclaude enforces

| Protection | How it works |
|:--|:--|
| **One directory** | The current directory is the only host folder shared. Home, its parents and system directories are refused. |
| **No privileges** | No Linux capabilities, no way to gain root, no access to Docker. Files stay owned by you. |
| **Minimal environment** | Only terminal, time zone, Anthropic and git identity variables are passed in. |
| **Protected git setup** | `.git/config` and `.git/hooks` are read-only, because git on your machine runs commands found there. |

### What it does not

No sandbox covers everything. Know these limits before you rely on it.

| Risk | What to know |
|:--|:--|
| **Your project files** | Claude can change or delete anything in the directory. Commit first, especially with `--yolo`. |
| **Code you run later** | Build scripts, `.husky` hooks and editor tasks edited in the sandbox run with full access on your machine. Git protection covers the common paths, not all of them (submodule hooks, for example). Review changes first. |
| **The network** | Internet access is open, and services on your machine or local network may be reachable. Malicious code could send out project contents or your saved Claude login. |
| **Shared state** | Projects with the same [profile](#profiles), or with none, share one login, history, toolchains and settings, including any MCP keys you import. A session can read those projects' transcripts and alter shared settings or tools, but cannot see their files. |
| **Container escapes** | Isolation is only as strong as Docker and the kernel beneath it. |

## FAQ

<details>
<summary><b>Can Claude push to GitHub?</b></summary>
<br>

Not by default, because your SSH keys and git credentials stay outside. To allow it, run `gh auth login` inside `safeclaude self shell`. That login is saved for every session with the same [profile](#profiles).

</details>

<details>
<summary><b>Can it use my existing Claude settings and MCP servers?</b></summary>
<br>

Yes. safeclaude offers to copy them on first launch, and `safeclaude self import` does it at any time. Add `--dry-run` to see the list without copying.

| | |
|:--|:--|
| **Copied** | `CLAUDE.md`, rules, skills, agents, commands, output styles, themes, keybindings, and settings known to be safe |
| **Copied if you agree to each one** | Web-based MCP servers, including any keys in their settings |
| **Only if you name it** | MCP servers that run a program or live on your machine: `--mcp NAME` |
| **Never copied** | Your login, session history, plugins, hooks, and environment variables from your settings |

It is a one-way copy. Your `~/.claude` folder is never mounted, and nothing in the sandbox can change it. That matters because hooks in that folder run commands on your machine.

Run the import again after you change your setup. It replaces files and settings of the same name and deletes nothing.

</details>

<details>
<summary><b>Why do I have to log in again?</b></summary>
<br>

You log in once for safeclaude, or once per [profile](#profiles), not once per project. Your existing login is not copied because its refresh token works only once: two copies would sign each other out.

</details>

<details>
<summary><b>Why doesn't git work in my subdirectory or worktree?</b></summary>
<br>

The git data lives outside the directory you started in, so the container cannot see it. Start safeclaude from the root of the main repository.

</details>

<details>
<summary><b>Why do my <code>node_modules</code> or virtualenvs fail?</b></summary>
<br>

The container runs Linux. Dependencies compiled on macOS may need reinstalling inside it, and the reverse.

</details>

<details>
<summary><b>Why is <code>--yolo</code> refused?</b></summary>
<br>

Claude Code does not skip permission checks for root. This affects you if you run as root or use rootless Docker.

</details>

## Contributing

Bug reports and pull requests are welcome. [CONTRIBUTING.md](CONTRIBUTING.md) covers building, testing and releasing.

Found a way out of the sandbox? Please report it privately, as described in [SECURITY.md](SECURITY.md).

---

<div align="center">
<sub>

[MIT licensed](LICENSE). An unofficial project, not affiliated with or endorsed by Anthropic. Claude is a trademark of Anthropic.

</sub>
</div>
