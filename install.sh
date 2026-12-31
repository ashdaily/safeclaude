#!/bin/sh
# Installs safeclaude:
#   curl -fsSL https://ashdaily.github.io/safeclaude/install.sh | sh
# Uses Homebrew on macOS and apt on Debian/Ubuntu when available. Otherwise it
# puts a checksum-verified binary in ~/.local/bin.
set -eu

PAGES=${SAFECLAUDE_PAGES_URL:-https://ashdaily.github.io/safeclaude}
RELEASES=${SAFECLAUDE_RELEASES_URL:-https://github.com/ashdaily/safeclaude/releases/latest/download}

say() { echo "safeclaude: $*"; }
die() { echo "safeclaude: $*" >&2; exit 1; }
have() { command -v "$1" >/dev/null 2>&1; }

as_root() {
  if [ "$(id -u)" -eq 0 ]; then "$@"; else sudo "$@"; fi
}

install_apt() {
  say "adding the safeclaude apt repository (this may ask for your password)"
  curl -fsSL "$PAGES/apt/safeclaude.gpg" -o "$tmp/safeclaude.gpg"
  echo "deb [signed-by=/etc/apt/keyrings/safeclaude.gpg] $PAGES/apt stable main" >"$tmp/safeclaude.list"
  as_root install -d -m 0755 /etc/apt/keyrings
  as_root install -m 0644 "$tmp/safeclaude.gpg" /etc/apt/keyrings/safeclaude.gpg
  as_root install -m 0644 "$tmp/safeclaude.list" /etc/apt/sources.list.d/safeclaude.list
  as_root apt-get update
  # Docker is only recommended by the package; installing it is the user's call.
  as_root apt-get install -y --no-install-recommends safeclaude
}

install_binary() {
  os=$(uname -s | tr '[:upper:]' '[:lower:]')
  case $os in darwin | linux) ;; *) die "unsupported system: $os (on Windows, use WSL)" ;; esac
  case $(uname -m) in
    x86_64 | amd64) arch=amd64 ;;
    arm64 | aarch64) arch=arm64 ;;
    *) die "unsupported processor: $(uname -m)" ;;
  esac
  file=safeclaude_${os}_$arch.tar.gz
  curl -fsSL "$RELEASES/$file" -o "$tmp/$file"
  curl -fsSL "$RELEASES/checksums.txt" -o "$tmp/checksums.txt"
  want=$(awk -v f="$file" '$2 == f { print $1 }' "$tmp/checksums.txt")
  if have sha256sum; then got=$(sha256sum "$tmp/$file"); else got=$(shasum -a 256 "$tmp/$file"); fi
  got=${got%% *}
  [ -n "$want" ] && [ "$want" = "$got" ] || die "checksum mismatch for $file; nothing was installed"
  tar -xzf "$tmp/$file" -C "$tmp" safeclaude
  mkdir -p "$HOME/.local/bin"
  install -m 0755 "$tmp/safeclaude" "$HOME/.local/bin/safeclaude"
  say "installed to $HOME/.local/bin/safeclaude"
  case :$PATH: in
    *":$HOME/.local/bin:"*) ;;
    *) say "add $HOME/.local/bin to your PATH to run it" ;;
  esac
}

# A function, so that a partly downloaded script does nothing.
main() {
  have curl || die "curl is required"
  tmp=$(mktemp -d)
  trap 'rm -rf "$tmp"' EXIT
  if [ "$(uname -s)" = Darwin ] && have brew; then
    brew install ashdaily/tap/safeclaude
  elif have apt-get && have dpkg && { [ "$(id -u)" -eq 0 ] || have sudo; }; then
    install_apt
  else
    install_binary
  fi
  have docker || say "Docker is required and was not found: https://docs.docker.com/get-docker/"
  say "done. Run safeclaude in any project directory."
}

main
