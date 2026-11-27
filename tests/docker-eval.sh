#!/usr/bin/env bash
# Runs tests/eval.sh on a machine without Nix, inside Docker: installs Nix in
# an Alpine container, evaluates the example federation through clan-core
# and, with BUILD=1 (the default here), builds pol V0.3 and starts one
# city host. The Nix store lives in the volume cclan-nix, so the second run
# takes minutes instead of an hour; `docker volume rm cclan-nix` frees it.
#
#   tests/docker-eval.sh                     pol origin/main from ~/src/pol
#   POL=/path/to/pol tests/docker-eval.sh
#   POL_REV=HEAD tests/docker-eval.sh        the branch the checkout is on instead
#
# Environment:
#   POL           pol checkout (default ~/src/pol); only committed
#                 files are used, never its working tree
#   POL_REV       the pol revision the cities run (default origin/main when the
#                 checkout has it, else HEAD): what goes live is what is tested
#   PROXY         proxy for the container (default: Docker Desktop's own,
#                 http://http.docker.internal:3128, which follows the system proxy);
#                 PROXY= turns it off
#   BUILD         1 builds pol and starts a city host (default), empty only evaluates
#   NPM_DEPS_HASH pol's npm dependency hash (see tests/eval.sh); computed in
#                 the container from the pol revision when empty
#   NPM_MIRROR    fetch pol's npm dependencies from this registry mirror,
#                 e.g. https://mirrors.cloud.tencent.com/npm (see tests/eval.sh)
#   PLATFORM      container platform (default linux/amd64, the example's machines)
set -euo pipefail

repo=$(cd "$(dirname "$0")/.." && pwd)
pol=${POL:-$HOME/src/pol}
proxy=${PROXY-http://http.docker.internal:3128}
build=${BUILD-1}
platform=${PLATFORM:-linux/amd64}
[ -d "$pol/.git" ] || { echo "no pol checkout at $pol (set POL)" >&2; exit 1; }
docker info >/dev/null 2>&1 || { echo "docker is not running" >&2; exit 1; }
want=${POL_REV:-}
if [ -z "$want" ]; then
  want=HEAD
  git -C "$pol" rev-parse -q --verify origin/main >/dev/null && want=origin/main
fi
rev=$(git -C "$pol" rev-parse --verify "$want^{commit}") || { echo "no revision $want in $pol" >&2; exit 1; }
echo "pol $want = $rev" >&2

# cclan for the container, built here when Go is around (eval.sh builds it
# with nix otherwise).
bin=$(mktemp -d)
trap 'rm -rf "$bin"' EXIT
if command -v go >/dev/null; then
  (cd "$repo" && CGO_ENABLED=0 GOOS=linux GOARCH="${platform#linux/}" go build -o "$bin/cclan" ./cmd/cclan)
fi

docker run --rm --platform "$platform" \
  -v cclan-nix:/nix \
  -v "$repo":/src/cclan:ro -v "$pol":/src/pol:ro -v "$bin":/src/bin:ro \
  -e http_proxy="$proxy" -e https_proxy="$proxy" -e HTTP_PROXY="$proxy" -e HTTPS_PROXY="$proxy" \
  -e BUILD="$build" -e POL_REV="$rev" -e NPM_MIRROR="${NPM_MIRROR:-}" -e NPM_DEPS_HASH="${NPM_DEPS_HASH:-}" \
  alpine:latest sh -euc '
    command -v nix >/dev/null || apk add -q nix git bash coreutils sed findutils curl >/dev/null
    mkdir -p /etc/nix
    cat > /etc/nix/nix.conf <<CONF
experimental-features = nix-command flakes
sandbox = false
filter-syscalls = false
build-users-group =
download-attempts = 10
connect-timeout = 30
CONF
    git config --global --add safe.directory "*"
    git config --global user.name cclan; git config --global user.email cclan@localhost
    mkdir /work && tar -C /src/cclan --exclude=./.git -cf - . | tar -C /work -xf -
    cd /work && git init -q && git add -A && git commit -qm harness
    git clone -q --no-checkout /src/pol /pol
    git -C /pol checkout -q "$POL_REV"
    [ ! -x /src/bin/cclan ] || export CCLAN=/src/bin/cclan
    if [ "$BUILD" = 1 ] && [ -z "$NPM_DEPS_HASH" ]; then
      NPM_DEPS_HASH=$(nix run nixpkgs#prefetch-npm-deps -- /pol/package-lock.json 2>/dev/null | tail -1)
      echo "pol npm_deps_hash = $NPM_DEPS_HASH" >&2
    fi
    export NPM_DEPS_HASH
    POL=/pol CLAN_FLAGS=--no-sandbox \
      nix shell "https://git.clan.lol/clan/clan-core/archive/main.tar.gz#clan-cli" -c bash tests/eval.sh
  '
