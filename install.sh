#!/bin/sh
# Installs cclan from the GitHub releases, for Linux and macOS:
#
#   curl -fsSL https://raw.githubusercontent.com/zuchiangmai/CClan/main/install.sh | sh
#
# The binary carries everything `cclan web` serves, the WebAssembly build
# included; nothing else is downloaded. It is checked against SHA256SUMS.
#
# A private repository's releases need a GitHub login: with the GitHub CLI
# logged in (gh auth login), the script downloads through gh instead, and
# the script itself comes from the repository the same way:
#
#   gh api repos/zuchiangmai/CClan/contents/install.sh -H 'Accept: application/vnd.github.raw' | sh
#
# Environment:
#   CCLAN_REPO     where the releases are (default: zuchiangmai/CClan)
#   CCLAN_RELEASE  a tag such as v0.3.0 (default: the latest release)
#   CCLAN_BIN      where to put cclan (default: ~/.local/bin)
#   CCLAN_BASE     a mirror of the release's files, in place of GitHub's
set -eu

repo=${CCLAN_REPO:-zuchiangmai/CClan}
release=${CCLAN_RELEASE:-latest}
bin=${CCLAN_BIN:-$HOME/.local/bin}

die() { echo "cclan install: $*" >&2; exit 1; }

case $(uname -s) in
Linux) os=linux ;;
Darwin) os=darwin ;;
*) die "no release for $(uname -s); build it with nix build github:$repo" ;;
esac
case $(uname -m) in
x86_64 | amd64) arch=amd64 ;;
aarch64 | arm64) arch=arm64 ;;
*) die "no release for $(uname -m)" ;;
esac
file=cclan-$os-$arch

if [ -n "${CCLAN_BASE:-}" ]; then
	base=$CCLAN_BASE
elif [ "$release" = latest ]; then
	base=https://github.com/$repo/releases/latest/download
else
	base=https://github.com/$repo/releases/download/$release
fi

fetch() {
	if command -v curl >/dev/null 2>&1; then
		curl -fsSL "$1" -o "$2"
	elif command -v wget >/dev/null 2>&1; then
		wget -qO "$2" "$1"
	else
		die "needs curl or wget"
	fi
}
sha256() {
	if command -v sha256sum >/dev/null 2>&1; then
		sha256sum "$1" | cut -d' ' -f1
	else
		shasum -a 256 "$1" | cut -d' ' -f1
	fi
}

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
if [ -z "${CCLAN_BASE:-}" ] && command -v gh >/dev/null 2>&1 && gh auth status >/dev/null 2>&1; then
	# gh reaches private repositories with the user's own login
	echo "cclan install: $file from $repo ($release) through gh"
	tag=$release
	[ "$tag" = latest ] && tag=$(gh release view -R "$repo" --json tagName -q .tagName) || true
	[ -n "$tag" ] || die "$repo has no release yet"
	gh release download "$tag" -R "$repo" -p "$file" -p SHA256SUMS -D "$tmp" || die "could not download $file of $tag"
	mv "$tmp/$file" "$tmp/cclan"
else
	echo "cclan install: $base/$file"
	fetch "$base/$file" "$tmp/cclan" || die "could not download $file (a private repository needs gh: gh auth login)"
	fetch "$base/SHA256SUMS" "$tmp/SHA256SUMS" || die "could not download SHA256SUMS"
fi
want=$(awk -v f="$file" '$2 == f { print $1 }' "$tmp/SHA256SUMS")
[ -n "$want" ] || die "SHA256SUMS has no $file"
[ "$want" = "$(sha256 "$tmp/cclan")" ] || die "$file does not match SHA256SUMS"

mkdir -p "$bin"
chmod 755 "$tmp/cclan"
mv "$tmp/cclan" "$bin/cclan"
"$bin/cclan" version
case ":$PATH:" in
*":$bin:"*) ;;
*) echo "cclan install: add $bin to PATH, e.g. export PATH=\"$bin:\$PATH\"" ;;
esac
echo "next: cclan init my-federation --domain example.org --write, then cclan web"
