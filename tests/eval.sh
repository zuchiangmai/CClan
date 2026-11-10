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
# then `cclan gen`, as `cclan up` would, so the nodes learn each other's keys.
#
# Environment:
#   SIBIAN     sibian-os checkout the nodes are built from (default: ~/src/sibian-os)
#   CLAN       clan executable (default: clan on PATH)
#   CCLAN      cclan executable (default: built from this repository with nix)
#   NIX_FLAGS  extra flags for `nix flake lock`, e.g. --override-input
#   CLAN_FLAGS extra flags for `clan vars generate`, e.g. --no-sandbox
#   EVAL_SYSTEM evaluate every machine for this platform instead of its own,
#              e.g. aarch64-linux on an ARM builder without x86_64 emulation
#   BUILD      non-empty: also build the nodes and start them (see below)
#   NPM_MIRROR with BUILD, fetch sibian-os's npm dependencies from this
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
sed -i "s|github:kurtpan666/cclan|path:$repo|" "$work/flake.nix"
sibian=${SIBIAN:-$HOME/src/sibian-os}
sed -i "s|^\(\s*sibian-os\.url = \)\"[^\"]*\";|\1\"git+file://$sibian\";|" "$work/flake.nix"
# The example ships public log keys without their secrets; let clan make a
# fresh pair, as it would for a new node.
rm -rf "$work/vars"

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

# What `cclan up` does next: compile again, so that every node's witness
# list carries the log keys clan has just generated for the other nodes.
cclan=${CCLAN:-}
if [ -z "$cclan" ]; then
  cclan=$(nix build --no-link --print-out-paths "path:$repo#cclan")/bin/cclan
fi
"$cclan" --no-color -C "$work" gen --write >&2
"$cclan" --no-color -C "$work" check >&2

# Per machine: the system derivation, whose ssh keys open root (operators
# everywhere, a city's stewards only on that city's machines), and for a
# node what serve.py starts with and the domains Caddy serves.
nix eval --json "path:$work#nixosConfigurations" --apply '
  cs: builtins.mapAttrs (_: c: {
    system = c.config.system.build.toplevel.drvPath;
    root = map (k: builtins.elemAt (builtins.filter builtins.isString (builtins.split " " k)) 2)
      c.config.users.users.root.openssh.authorizedKeys.keys;
    node = if c.config.systemd.services ? sibian then {
      start = c.config.systemd.services.sibian.serviceConfig.ExecStart;
      caddy = builtins.attrNames c.config.services.caddy.virtualHosts;
    } else null;
  }) cs'

# BUILD=1 goes further: builds what the first node's two systemd units run
# (sibian-os with `npm run build`, the pinned iroh relay), then starts every
# node of the federation from the store the way a machine would: the secret
# log.json clan vars generated, hub-data written by prepare.py from the
# node's generated settings, serve.py from the store. It checks that each
# node opens the log clan generated for it (its /log/key is the public var)
# and that the nodes cosign each other's checkpoints. Witnesses outside the
# federation (peers) are left out, and the witness URLs point at 127.0.0.1.
if [ -n "${BUILD:-}" ]; then
  nodes=$(nix eval --raw "path:$work#nixosConfigurations" --apply '
    cs: builtins.concatStringsSep " " (builtins.filter (n: cs.${n}.config.systemd.services ? sibian) (builtins.attrNames cs))')
  first=${nodes%% *}
  cfg="path:$work#nixosConfigurations.$first.config"
  if [ -n "${NPM_MIRROR:-}" ]; then
    # sibian-os's npm dependencies from a mirror. The cache keys stay the
    # lockfile's registry.npmjs.org URLs and every tarball is checked against
    # its integrity, so the output, and its npm_deps_hash, are the same.
    echo "fetching npm dependencies from $NPM_MIRROR" >&2
    nix build --no-link --impure --expr "(builtins.getFlake \"path:$work\").nixosConfigurations.$first.config.cclan.sibian.package.npmDeps.overrideAttrs (_: { NIX_NPM_REGISTRY_OVERRIDES = builtins.toJSON { \"registry.npmjs.org\" = \"$NPM_MIRROR\"; }; })" >&2
  fi
  echo "building the units of $first" >&2
  nix build --no-link "$cfg.systemd.units.\"sibian.service\".unit" "$cfg.systemd.units.\"sibian-iroh-relay.service\".unit" >&2
  pkg=$(nix build --no-link --print-out-paths "$cfg.cclan.sibian.package")
  py=$(nix build --no-link --print-out-paths "$cfg.cclan.sibian.package.python")
  run=$(mktemp -d)
  pids=()
  stop() { for p in ${pids[@]+"${pids[@]}"}; do kill "$p" 2>/dev/null || true; done; }
  trap 'stop; rm -rf "$work" "$tools" "$run"' EXIT

  # Every node's settings, its port, and the log.json clan vars made for it.
  port=8000
  for n in $nodes; do
    conf=$(nix build --no-link --print-out-paths "path:$work#nixosConfigurations.$n.config.environment.etc.\"cclan/sibian.json\".source")
    mkdir -p "$run/$n"
    cp "$conf" "$run/$n/settings.json"
    AGE_KEY="$secret" "$clan" vars get "$n" sibian-log/log.json --flake "$work" >"$run/$n/log.json"
    echo "$port" >"$run/$n/port"
    port=$((port + 1))
  done
  "$py/bin/python3" - "$run" $nodes <<'PY'
import json, os, sys
run, nodes = sys.argv[1], sys.argv[2:]
conf = {n: json.load(open(os.path.join(run, n, "settings.json"))) for n in nodes}
port = {n: int(open(os.path.join(run, n, "port")).read()) for n in nodes}
local = {conf[n]["about"]["origin"].split("/")[0] + "/witness": f"http://127.0.0.1:{port[n]}/log/witness" for n in nodes}
for n in nodes:
    c = dict(conf[n], logKey=os.path.join(run, n, "log.json"), keys={})
    c["witnesses"] = [dict(w, url=local[w["name"]]) for w in c["witnesses"] if w["name"] in local]
    c["quorum"] = min(c["quorum"], len(c["witnesses"]))
    json.dump(c, open(os.path.join(run, n, "conf.json"), "w"))
    print(n, "port", port[n], "witnesses", [w["name"] for w in c["witnesses"]], "quorum", c["quorum"], file=sys.stderr)
PY
  for n in $nodes; do
    "$py/bin/python3" "$repo/nix/sibian/prepare.py" "$run/$n/conf.json" "$run/$n/hub-data" >&2
    origin=$("$py/bin/python3" -c 'import json,sys; print(json.load(open(sys.argv[1]))["about"]["origin"])' "$run/$n/conf.json")
    no_proxy=127.0.0.1,localhost NO_PROXY=127.0.0.1,localhost SIBIAN_WITNESS_EVERY=1 \
      SIBIAN_SITE="$pkg/share/sibian/site" SIBIAN_LOG_ORIGIN="$origin" PYTHONDONTWRITEBYTECODE=1 \
      "$py/bin/python3" "$pkg/share/sibian/serve.py" "$(cat "$run/$n/port")" --keep "$run/$n/hub-data" >"$run/$n/serve.log" 2>&1 &
    pids+=($!)
  done
  get() { curl --noproxy '*' -fsS "$@"; }
  fail() { echo "FAIL: $*" >&2; for n in $nodes; do echo "--- $n serve.log" >&2; tail -20 "$run/$n/serve.log" >&2; done; exit 1; }
  for n in $nodes; do
    p=$(cat "$run/$n/port")
    for _ in $(seq 100); do get -o /dev/null "http://127.0.0.1:$p/_node" 2>/dev/null && break; sleep 0.3; done
    domain=$("$py/bin/python3" -c 'import json,sys; print(json.load(open(sys.argv[1]))["about"]["domain"])' "$run/$n/conf.json")
    echo "--- $n: hub-data" >&2
    ls "$run/$n/hub-data" "$run/$n/hub-data/tlog" >&2
    for path in /_node /log/key /hub/_door; do
      echo "--- $n $path" >&2
      get -H "Host: $domain" "http://127.0.0.1:$p$path" >&2 || fail "$n $path"
      echo >&2
    done
    want=$(cat "$work/vars/per-machine/$n/sibian-log/log.vkey/value")
    got=$(get "http://127.0.0.1:$p/log/key" | "$py/bin/python3" -c 'import json,sys; print(json.load(sys.stdin)["vkey"])')
    [ "$got" = "$want" ] || fail "$n opened log $got, clan vars published $want"
    echo "ok: $n runs the log clan vars generated, $got" >&2
    echo "--- $n /  (the pages)" >&2
    get -o /dev/null -w "%{http_code} %{size_download} bytes\n" "http://127.0.0.1:$p/" >&2 || fail "$n /"
  done
  # Each node pushes its checkpoint to its witnesses every second; wait for
  # every node's latest checkpoint to carry the cosignatures it asks for.
  for n in $nodes; do
    p=$(cat "$run/$n/port")
    need=$("$py/bin/python3" -c 'import json,sys; print(json.load(open(sys.argv[1]))["quorum"])' "$run/$n/conf.json")
    have=0
    for _ in $(seq 60); do
      have=$(get "http://127.0.0.1:$p/log/checkpoint?cosigned=1" | awk '/^— /{n++} END{print n-1}')
      [ "$have" -ge "$need" ] && break
      sleep 1
    done
    [ "$have" -ge "$need" ] || fail "$n has $have of $need cosignatures"
    echo "ok: $n checkpoint cosigned by $have of $need witnesses" >&2
    get "http://127.0.0.1:$p/log/checkpoint?cosigned=1" >&2
  done
  echo "ok: every node opened its clan vars log and is cosigned by the others" >&2
  # What `cclan audit` and the node's sibian-audit run, from the package:
  # the checkpoint signature, the whole tree, every witness's cosignature.
  for n in $nodes; do
    p=$(cat "$run/$n/port")
    echo "--- audit.py http://127.0.0.1:$p ($n)" >&2
    no_proxy=127.0.0.1,localhost NO_PROXY=127.0.0.1,localhost SIBIAN_AUDIT_DIR="$run/audit" \
      "$py/bin/python3" "$pkg/share/sibian/scripts/node/audit.py" "http://127.0.0.1:$p" >&2 || fail "audit.py $n"
  done
  echo "ok: audit.py from the package passes on every node" >&2
  # sibian-cities, which `cclan city found` runs over ssh, imports the
  # package's server/ too; no city is founded here, so it lists nothing.
  for n in $nodes; do
    SIBIAN_SERVER="$pkg/share/sibian" "$py/bin/python3" "$repo/nix/sibian/cities.py" "$run/$n/hub-data" >&2 || fail "cities.py $n"
  done
  echo "ok: sibian-cities runs against the package" >&2
fi
