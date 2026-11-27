#!/usr/bin/env bash
# Evaluates every machine of a federation through clan-core: the generated
# cclan/clan.json, the @cclan services and the clan-core services together.
# Nothing is built or deployed; a machine passes when its whole NixOS system
# derivation can be instantiated.
#
#   tests/eval.sh [federation-dir]        default: examples/zuzalu
#
# clan services read some generated public values (host keys, mesh prefixes)
# while evaluating, so the harness first runs the real `clan vars generate`
# against a throwaway copy, with a throwaway age key and --fake-prompts, and
# then `cclan gen` and `cclan check`, as `cclan up` would.
#
# tests/pol-module.nix evaluates the @cclan/pol module alone, with nixpkgs
# and no clan-core; this harness is the whole federation through clan.
#
# Environment:
#   POL        pol V0.3 checkout the cities are built from (default: ~/src/pol)
#   CLAN       clan executable (default: clan on PATH)
#   CCLAN      cclan executable (default: built from this repository with nix)
#   NIX_FLAGS  extra flags for `nix flake lock`, e.g. --override-input
#   CLAN_FLAGS extra flags for `clan vars generate`, e.g. --no-sandbox
#   EVAL_SYSTEM evaluate every machine for this platform instead of its own,
#              e.g. aarch64-linux on an ARM builder without x86_64 emulation
#   BUILD      non-empty: also build pol and start one city host (see below)
#   NPM_MIRROR with BUILD, fetch pol's npm dependencies from this
#              registry mirror (a URL with a path, such as
#              https://mirrors.cloud.tencent.com/npm); the result is the same
#   NPM_DEPS_HASH  pol's npm dependency hash for `[pol] npm_deps_hash` of the
#              copy (`prefetch-npm-deps <pol>/package-lock.json`); without
#              it BUILD stops at pol's dependencies and prints the hash
#   KEEP       non-empty: keep the throwaway federation (and its age key) and
#              print where it is, to look at its vars with `clan vars get`
set -euo pipefail

repo=$(cd "$(dirname "$0")/.." && pwd)
src=${1:-$repo/examples/zuzalu}
clan=${CLAN:-clan}
work=$(mktemp -d)
cleanup() {
  if [ -n "${KEEP:-}" ]; then
    echo "kept: $work (AGE_KEY is in $work/.age-key)" >&2
    rm -rf "$@"
  else
    rm -rf "$work" "$@"
  fi
}
trap 'cleanup' EXIT

cp -r "$src"/. "$work"/
cp "$repo/internal/scaffold/federation/flake.nix" "$work/flake.nix"
sed -i "s|github:zuchiangmai/CClan|path:$repo|" "$work/flake.nix"
pol=${POL:-$HOME/src/pol}
sed -i "s|^\(\s*pol\.url = \)\"[^\"]*\";|\1\"git+file://$pol\";|" "$work/flake.nix"
if [ -n "${NPM_DEPS_HASH:-}" ]; then
  sed -i "s|^# npm_deps_hash = .*|npm_deps_hash = \"$NPM_DEPS_HASH\"|" "$work/cclan.toml"
  grep -q "^npm_deps_hash = \"$NPM_DEPS_HASH\"" "$work/cclan.toml" || { echo "no [pol] npm_deps_hash line to set in $src/cclan.toml" >&2; exit 1; }
fi

# shellcheck disable=SC2086
nix flake lock ${NIX_FLAGS:-} "path:$work"

key=$(nix shell --inputs-from "path:$work" nixpkgs#age -c age-keygen 2>/dev/null)
pub=$(printf '%s\n' "$key" | sed -n 's/^# public key: //p')
secret=$(printf '%s\n' "$key" | grep '^AGE-SECRET-KEY-')
[ -z "${KEEP:-}" ] || printf '%s\n' "$secret" >"$work/.age-key"

# Real machines get hardware from `clan machines init-hardware-config` and
# `clan templates apply disk`; the harness stands in for both, and encrypts
# every secret to the throwaway key instead of the operators'.
cat > "$work/clan.nix" <<EOF
{ lib, ... }:
let
  generated = builtins.fromJSON (builtins.readFile ./cclan/clan.json);
in
{
  imports = [ generated ];
  vars.settings.recipients = lib.mkForce {
    default = [ "$pub" ];
    hosts = { };
  };
  machines = builtins.mapAttrs (_: _: {
    nixpkgs.hostPlatform = lib.mkIf ("${EVAL_SYSTEM:-}" != "") (lib.mkForce "${EVAL_SYSTEM:-}");
    fileSystems."/" = {
      device = "/dev/disk/by-label/nixos";
      fsType = "ext4";
    };
    boot.loader.grub.devices = [ "/dev/vda" ];
  }) generated.inventory.machines;
}
EOF

git -C "$work" init -q
git -C "$work" add -A
git -C "$work" -c user.name=cclan -c user.email=cclan@localhost commit -qm harness

# Prompts (a city's API keys, an app's SMTP password) would wait for a
# person. clan declares --fake-prompts but does not act on it yet, so answer
# every prompt through clan's own test hook, MOCK_PROMPT_RESPONSE.
tools=$(mktemp -d)
trap 'cleanup "$tools"' EXIT
clan_bin=$(readlink -f "$(command -v "$clan")")
wrapped="$(dirname "$clan_bin")/.clan-wrapped"
if [ -f "$wrapped" ]; then
  sed 's|^from clan_cli.cli import main$|import itertools, clan_lib.vars.prompt as _prompt\n_prompt.MOCK_PROMPT_RESPONSE = itertools.repeat("cclan-test")\nfrom clan_cli.cli import main|' \
    "$wrapped" >"$tools/clan-wrapped"
  sed "s|$wrapped|$tools/clan-wrapped|" "$clan_bin" >"$tools/clan"
  chmod +x "$tools/clan" "$tools/clan-wrapped"
  clan="$tools/clan"
fi

# shellcheck disable=SC2086
AGE_KEY="$secret" "$clan" vars generate --flake "$work" ${CLAN_FLAGS:-} >&2

cclan=${CCLAN:-}
if [ -z "$cclan" ]; then
  cclan=$(nix build --no-link --print-out-paths "path:$repo#cclan")/bin/cclan
fi
"$cclan" --no-color -C "$work" gen --write >&2
"$cclan" --no-color -C "$work" check >&2

# Every city's API keys came through clan vars: the generator pol-<city>-keys
# of its machine holds an env file with one line per key it asked for
# (every prompt was answered "cclan-test" above).
nix eval --raw --impure --expr '
  let inv = (builtins.fromJSON (builtins.readFile '"$work"'/cclan/clan.json)).inventory;
      ms = inv.instances."cclan-pol".roles.node.machines;
  in builtins.concatStringsSep "\n" (builtins.concatLists (builtins.attrValues (builtins.mapAttrs (m: v:
    map (c: "${m} ${c.name} ${builtins.concatStringsSep "," c.keys}") (builtins.filter (c: c.keys != [ ]) v.settings.cities)) ms)))' |
  while read -r machine city keys || [ -n "${machine:-}" ]; do
    env=$(AGE_KEY="$secret" "$clan" vars get "$machine" "pol-$city-keys/env" --flake "$work")
    for k in ${keys//,/ }; do
      printf '%s\n' "$env" | grep -qx "$k=cclan-test" || { echo "FAIL: $city on $machine: no $k in pol-$city-keys/env" >&2; exit 1; }
    done
    echo "ok: $city on $machine has ${keys//,/ } from clan vars" >&2
  done

# Per machine: the system derivation, whose ssh keys open root (operators
# everywhere, a city's stewards only on that city's machines), and for a
# machine with cities the pol units, their vars and the names Caddy serves.
nix eval --json "path:$work#nixosConfigurations" --apply '
  cs: builtins.mapAttrs (_: c: let
    units = builtins.filter (n: builtins.substring 0 4 n == "pol-") (builtins.attrNames c.config.systemd.services);
  in {
    system = c.config.system.build.toplevel.drvPath;
    root = map (k: builtins.elemAt (builtins.filter builtins.isString (builtins.split " " k)) 2)
      c.config.users.users.root.openssh.authorizedKeys.keys;
    pol = if units == [ ] then null else {
      inherit units;
      generators = builtins.filter (n: builtins.substring 0 4 n == "pol-") (builtins.attrNames c.config.clan.core.vars.generators);
      caddy = builtins.attrNames c.config.services.caddy.virtualHosts;
    };
  }) cs'

# BUILD=1 goes further: builds pol (the workshop apps and the web pages) and
# the pol units of the first machine with cities, then starts that
# machine's first city host from the store with the layer cclan wrote for
# it (tests/pol-host.sh: data and port in a temporary directory, pol's
# development directory on 127.0.0.1 instead of the real one) and waits
# for /.well-known/pol-city to answer with the DID the host made.
if [ -n "${BUILD:-}" ]; then
  machines=$(nix eval --raw "path:$work#nixosConfigurations" --apply '
    cs: builtins.concatStringsSep " " (builtins.filter (n: cs.${n}.config.environment.etc ? "cclan/pol.json") (builtins.attrNames cs))')
  first=${machines%% *}
  cfg="path:$work#nixosConfigurations.$first.config"
  if [ -n "${NPM_MIRROR:-}" ]; then
    # pol's npm dependencies from a mirror. The cache keys stay the
    # lockfile's registry.npmjs.org URLs and every tarball is checked against
    # its integrity, so the result is the same as from the registry.
    nix build --no-link --impure --expr "(builtins.getFlake \"path:$work\").nixosConfigurations.$first.config.cclan.pol.package.npmDeps.overrideAttrs (_: { NIX_NPM_REGISTRY_OVERRIDES = builtins.toJSON { \"registry.npmjs.org\" = \"$NPM_MIRROR\"; }; })" >&2
  fi
  pkg=$(nix build --no-link --print-out-paths "$cfg.cclan.pol.package")
  node=$(nix build --no-link --print-out-paths "$cfg.cclan.pol.package.nodejs")
  units=$(nix eval --raw "$cfg.systemd.units" --apply 'us: builtins.concatStringsSep " " (builtins.filter (n: builtins.substring 0 4 n == "pol-") (builtins.attrNames us))')
  for u in $units; do nix build --no-link "$cfg.systemd.units.\"$u\".unit" >&2; done
  echo "ok: built pol and $units on $first" >&2

  # The first city of that machine, from the store, through tests/pol-host.sh:
  # the compiled layer, with pol's development directory on 127.0.0.1.
  city=$(nix eval --raw "$cfg.environment.etc.\"cclan/pol.json\".text" --apply 't: (builtins.head (builtins.fromJSON t).cities).name')
  PATH="$node/bin:$PATH" POL="$pkg/share/pol" bash "$repo/tests/pol-host.sh" "$city" "$work" || { echo "FAIL: $city from the store" >&2; exit 1; }
  echo "ok: $city runs from the store" >&2
fi
