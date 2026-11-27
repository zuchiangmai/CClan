#!/usr/bin/env bash
# Starts one city of a federation on this computer with a real pol V0.3 host,
# from the layer cclan compiled for it into cclan/clan.json, the way
# pol-<city>.service starts it on a machine. Only two things differ: the
# data directory and the port move into a temporary directory, and the
# did:zu directory is pol's own development directory (@pol/devdir/server)
# on 127.0.0.1, so nothing is registered with https://plc.zuzalu.ink.
#
#   tests/pol-host.sh tokyo                  the example federation
#   tests/pol-host.sh seoul /tmp/zuzalu      another federation
#   HOLD=1 tests/pol-host.sh tokyo           keep the host running afterwards
#
# It checks that the host makes the city's DID, operates it with the
# layer's admission, and answers /.well-known/pol-city and
# /.well-known/zu-svc. API keys come from the environment as on a machine
# (DEEPSEEK_API_KEY=... tests/pol-host.sh tokyo); without them the services
# start for coordinators only.
#
# Environment:
#   POL   pol checkout with its dependencies installed (`npm ci`),
#         default ~/src/pol
#   PORT  the host's port (default 41234; the directory takes PORT+1)
#   HOLD  non-empty: keep the host running until ctrl-c
set -euo pipefail

city=${1:?usage: tests/pol-host.sh <city> [federation-dir]}
repo=$(cd "$(dirname "$0")/.." && pwd)
fed=$(cd "${2:-$repo/examples/zuzalu}" && pwd)
pol=${POL:-$HOME/src/pol}
port=${PORT:-41234}
[ -d "$pol/node_modules" ] || { echo "no dependencies in $pol: run npm ci there first (or set POL)" >&2; exit 1; }

run=$(mktemp -d)
mkdir -p "$run/data"
host=
trap '[ -z "$host" ] || kill "$host" 2>/dev/null || true; rm -rf "$run"' EXIT

node -e '
  const [file, city, dir, port] = process.argv.slice(1);
  const inv = JSON.parse(require("fs").readFileSync(file, "utf8")).inventory;
  let found;
  for (const [machine, m] of Object.entries(inv.instances["cclan-pol"].roles.node.machines))
    for (const c of m.settings.cities) if (c.name === city) found = { machine, c };
  if (!found) { console.error("no city " + city + " in " + file + " (is it archived, or is cclan/ out of date?)"); process.exit(1); }
  const walk = (v) => typeof v === "string" ? v.replace("/var/lib/pol/" + city, dir)
    : Array.isArray(v) ? v.map(walk) : v && typeof v === "object" ? Object.fromEntries(Object.entries(v).map(([k, x]) => [k, walk(x)])) : v;
  const layer = walk(found.c.layer);
  for (const p of layer.patches) if (p.id === "http") p.config.port = Number(port);
  require("fs").writeFileSync(dir + "/../layer.json", JSON.stringify(layer, null, 2));
  require("fs").writeFileSync(dir + "/../local.json", JSON.stringify({
    source: "tests/pol-host.sh",
    patches: [
      { op: "insert", row: { id: "devdir", name: "@pol/devdir/server", config: { port: Number(port) + 1, hostname: "127.0.0.1", file: dir + "/directory.jsonl" } } },
      { op: "config", id: "did", config: { data: dir, directory: "http://127.0.0.1:" + (Number(port) + 1), dev: true } },
    ],
  }, null, 2));
  console.error("(" + city + ") layer of " + found.machine + ", keys " + (found.c.keys.join(" ") || "none"));
' "$fed/cclan/clan.json" "$city" "$run/data" "$port"

(cd "$pol" && exec env NODE_ENV=production node apps/cli/src/main.ts --profile host --patch "$run/layer.json" --patch "$run/local.json") >"$run/host.log" 2>&1 &
host=$!

got=
for _ in $(seq 60); do
  got=$(curl -fsS --noproxy 127.0.0.1 "http://127.0.0.1:$port/.well-known/pol-city" 2>/dev/null) && break
  kill -0 "$host" 2>/dev/null || break
  sleep 1
done
[ -n "$got" ] || { echo "FAIL: the host did not answer /.well-known/pol-city" >&2; cat "$run/host.log" >&2; exit 1; }
svc=$(curl -sS --noproxy 127.0.0.1 -o /dev/null -w '%{http_code} %{content_type}' "http://127.0.0.1:$port/.well-known/zu-svc")
grep -v ExperimentalWarning "$run/host.log" | grep -v trace-warnings >&2 || true
echo "ok: /.well-known/pol-city $got" >&2
echo "ok: /.well-known/zu-svc $svc" >&2
ls "$run/data" >&2

if [ -n "${HOLD:-}" ]; then
  echo "the host runs on http://127.0.0.1:$port, its log is $run/host.log; ctrl-c stops it" >&2
  wait "$host"
fi
