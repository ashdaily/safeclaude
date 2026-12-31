#!/usr/bin/env bash
# Builds a signed apt repository from .deb files.
# Usage: build-repo.sh DEB_DIR OUT_DIR GPG_KEY_ID
# Needs apt-utils and gnupg, with the secret key already imported.
set -euo pipefail

debs=$(cd "$1" && pwd)
key=$3
mkdir -p "$2"
cd "$2"

mkdir -p pool dists/stable
cp "$debs"/*.deb pool/
for arch in amd64 arm64; do
  dir=dists/stable/main/binary-$arch
  mkdir -p "$dir"
  apt-ftparchive --arch "$arch" packages pool >"$dir/Packages"
  # Only files named *_$arch.deb are picked up; others are skipped silently.
  [ -s "$dir/Packages" ] || { echo "no packages found for $arch" >&2; exit 1; }
  gzip -9nk "$dir/Packages"
done
apt-ftparchive \
  -o APT::FTPArchive::Release::Origin=safeclaude \
  -o APT::FTPArchive::Release::Label=safeclaude \
  -o APT::FTPArchive::Release::Suite=stable \
  -o APT::FTPArchive::Release::Codename=stable \
  -o APT::FTPArchive::Release::Architectures="amd64 arm64" \
  -o APT::FTPArchive::Release::Components=main \
  release dists/stable >Release.tmp
mv Release.tmp dists/stable/Release

gpg --batch --yes --local-user "$key" --clearsign -o dists/stable/InRelease dists/stable/Release
gpg --batch --yes --local-user "$key" --armor --detach-sign -o dists/stable/Release.gpg dists/stable/Release
gpg --batch --yes --export "$key" >safeclaude.gpg
