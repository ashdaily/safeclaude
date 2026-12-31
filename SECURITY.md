# Security policy

safeclaude exists to keep Claude Code inside one directory. If you find a way out, please report it.

## Report a vulnerability

**Please do not open a public issue.** Use [private vulnerability reporting](https://github.com/ashdaily/safeclaude/security/advisories/new) instead. Only you and the maintainer can see the report.

Please include:

- what the sandbox let you reach or do
- the steps to reproduce it
- the output of `safeclaude self version`, your operating system and your Docker version

This is a small project maintained by one person. You will get a reply as soon as possible, and credit in the published advisory if you want it.

## What counts

| In scope | Examples |
|:--|:--|
| **Reaching host files** | Reading or changing anything outside the current directory |
| **Crossing profiles** | Reading or changing the saved state of another [profile](README.md#profiles), or switching the profile of a later session |
| **Running code on the host** | Getting around the protection of `.git/config` or `.git/hooks` |
| **Gaining privileges** | Becoming root in the container, regaining capabilities, or reaching Docker |
| **Leaking secrets** | Passing in environment variables that were not asked for, or `self import` copying something it says it will not |
| **Tampering with releases** | Problems in the install script, apt repository, Homebrew formula or container image |

The [limits listed in the README](README.md#what-it-does-not) are known and by design, such as open internet access and changes to your project files. Ideas for narrowing them are welcome as public issues.

Report problems in Claude Code itself to [Anthropic](https://www.anthropic.com/responsible-disclosure-policy), and problems in Docker to [Docker](https://www.docker.com/trust/vulnerability-disclosure-policy/).

## Supported versions

Only the [latest release](https://github.com/ashdaily/safeclaude/releases/latest) receives fixes. Update with `brew upgrade safeclaude`, `apt upgrade`, or by running the install script again.
