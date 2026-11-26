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
set -euo pipefail

repo=$(cd "$(dirname "$0")/.." && pwd)
src=${1:-$repo/examples/zuzalu}
clan=${CLAN:-clan}
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

cp -r "$src"/. "$work"/
cp "$repo/internal/scaffold/federation/flake.nix" "$work/flake.nix"
sed -i "s|github:zuchiangmai/CClan|path:$repo|" "$work/flake.nix"
pol=${POL:-$HOME/src/pol}
sed -i "s|^\(\s*pol\.url = \)\"[^\"]*\";|\1\"git+file://$pol\";|" "$work/flake.nix"

# shellcheck disable=SC2086
nix flake lock ${NIX_FLAGS:-} "path:$work"

key=$(nix shell --inputs-from "path:$work" nixpkgs#age -c age-keygen 2>/dev/null)
pub=$(printf '%s\n' "$key" | sed -n 's/^# public key: //p')
secret=$(printf '%s\n' "$key" | grep '^AGE-SECRET-KEY-')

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
trap 'rm -rf "$work" "$tools"' EXIT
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
# it, its data directory and port moved into a temporary directory, and
# waits for /.well-known/pol-city to answer with the city's DID. The host
# makes the DID itself (cities.create) and registers it with the layer's
# directory, so this step needs the network.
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

  run=$(mktemp -d)
  trap 'rm -rf "$work" "$tools" "$run"; kill $(jobs -p) 2>/dev/null || true' EXIT
  city=$(nix eval --raw "$cfg.environment.etc.\"cclan/pol.json\".text" --apply 't: (builtins.head (builtins.fromJSON t).cities).name')
  port=$(( $(od -An -N2 -tu2 /dev/urandom | tr -d ' ') % 10000 + 40000 ))
  # The layer as compiled into cclan/clan.json, data and port moved.
  "$node/bin/node" -e '
    const [file, machine, city, dir, port] = process.argv.slice(1);
    const inv = JSON.parse(require("fs").readFileSync(file, "utf8")).inventory;
    const c = inv.instances["cclan-pol"].roles.node.machines[machine].settings.cities.find((c) => c.name === city);
    const walk = (v) => typeof v === "string" ? v.replace("/var/lib/pol/" + city, dir)
      : Array.isArray(v) ? v.map(walk) : v && typeof v === "object" ? Object.fromEntries(Object.entries(v).map(([k, x]) => [k, walk(x)])) : v;
    const out = walk(c.layer);
    for (const p of out.patches) if (p.id === "http") p.config.port = Number(port);
    console.log(JSON.stringify(out));
  ' "$work/cclan/clan.json" "$first" "$city" "$run/data" "$port" >"$run/layer.json"
  mkdir -p "$run/data"
  (cd "$pkg/share/pol" && NODE_ENV=production "$node/bin/node" apps/cli/src/main.ts --profile host --patch "$run/layer.json" >"$run/host.log" 2>&1) &
  for _ in $(seq 120); do
    if got=$(curl -fsS --noproxy 127.0.0.1 "http://127.0.0.1:$port/.well-known/pol-city" 2>/dev/null); then break; fi
    sleep 1
  done
  [ -n "${got:-}" ] || { echo "FAIL: $city host did not answer /.well-known/pol-city" >&2; tail -40 "$run/host.log" >&2; exit 1; }
  echo "ok: $city host answers $got" >&2
fi
