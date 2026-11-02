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
# against a throwaway copy, with a throwaway age key and --fake-prompts.
#
# Environment:
#   CLAN       clan executable (default: clan on PATH)
#   NIX_FLAGS  extra flags for `nix flake lock`, e.g. --override-input
#   CLAN_FLAGS extra flags for `clan vars generate`, e.g. --no-sandbox
set -euo pipefail

repo=$(cd "$(dirname "$0")/.." && pwd)
src=${1:-$repo/examples/zuzalu}
clan=${CLAN:-clan}
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

cp -r "$src"/. "$work"/
cp "$repo/internal/scaffold/federation/flake.nix" "$work/flake.nix"
sed -i "s|github:kurtpan666/cclan|path:$repo|" "$work/flake.nix"

# shellcheck disable=SC2086
nix flake lock ${NIX_FLAGS:-} "path:$work" 2>/dev/null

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

# Prompts (an app's SMTP password, Grafana's admin name) would wait for a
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

# Per machine: the system derivation, and whose ssh keys open root. The
# keys are how tenancy shows up on a machine: operators everywhere, a
# city's stewards only on that city's machines.
nix eval --json "path:$work#nixosConfigurations" --apply '
  cs: builtins.mapAttrs (_: c: {
    system = c.config.system.build.toplevel.drvPath;
    root = map (k: builtins.elemAt (builtins.filter builtins.isString (builtins.split " " k)) 2)
      c.config.users.users.root.openssh.authorizedKeys.keys;
  }) cs'
