# Contributing

## Build and run

You need Go and Docker.

```sh
docker build -t safeclaude:dev image
go build -o safeclaude ./cmd/safeclaude
```

Development builds use the local `safeclaude:dev` image. Set `SAFECLAUDE_VOLUME` to a different name to keep test state separate from your own login and history.

## Test

| Command | What it covers |
|:--|:--|
| `go test ./...` | Unit tests |
| `test/e2e.sh` | Isolation, profiles, updates and languages, in real containers. Needs internet access |
| `test/packaging.sh dist` | Install script and apt repository. Run `goreleaser release --snapshot --clean` first |

CI runs all of these on every pull request. Changes to what the container can see or do should come with a check in `test/e2e.sh`.

## Project layout

| Path | Contents |
|:--|:--|
| `internal/cli` | Options and commands |
| `internal/profile` | Which saved state each folder uses |
| `internal/sandbox` | Directory checks, git protection and the `docker run` arguments |
| `image` | Container image, and the entrypoint that installs and updates Claude Code |
| `packaging`, `install.sh` | Homebrew formula, apt repository and install script |

## Release

For maintainers. Pushing a `vX.Y.Z` tag runs the tests, then publishes the container image, binaries, Homebrew formula and apt repository.

| Requirement | Purpose |
|:--|:--|
| `APT_SIGNING_KEY` secret | Signs the apt repository. An armored GPG private key without a passphrase |
| `TAP_GITHUB_TOKEN` secret | Updates `ashdaily/homebrew-tap`. Needs write access to its contents |
| GitHub Pages | Hosts the apt repository and install script. Deploys from GitHub Actions |
| Public `safeclaude` container package | Lets users download the image |
