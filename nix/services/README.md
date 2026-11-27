# @cclan services

clan services that CClan's compiler instantiates from `cclan.toml` and
`cities/*.toml`. They are ordinary `clan.service` modules: a federation can
also use them by hand in its own inventory with `module.input = "cclan"`.

| service         | role      | what it runs                                                         |
|-----------------|-----------|----------------------------------------------------------------------|
| `@cclan/base`   | `default` | platform, time zone, state version; Caddy as the only 80/443 listener |
| `@cclan/pol`    | `node`    | pol V0.3 city hosts, one per city, with iroh relays, Caddy and vars |
| `@cclan/portal` | `default` | the federation's front door (the order site) and its registry         |
| `@cclan/app`    | `default` | any OCI image with generated secrets, prompts, PostgreSQL, volumes    |

Every setting below is written by `cclan gen` into `cclan/clan.json`; the
spec keys they come from are in docs/spec.md.

## @cclan/base

Every CClan machine is in it, with `federation`, `owner` (a city or
`commons`), `system`, `timezone` and `acmeEmail`. It sets
`nixpkgs.hostPlatform` until nixos-facter reports the real one, the time
zone of the owning city, the Caddy ACME account, and opens 80/443 when Caddy
runs. Anything a clan-core service serves through nginx (monitoring, say) is
moved to 127.0.0.1:8080 and published through Caddy, so every name on a
machine gets automatic HTTPS from one listener. `/etc/cclan/machine.json`
says which federation and owner the machine belongs to.

## @cclan/pol

One instance, `cclan-pol`, with one `node` entry per machine that hosts
cities. pol V0.3 runs one city per host process, so a machine with three
cities runs three hosts. The settings:

| setting       | what it is                                                          |
|---------------|---------------------------------------------------------------------|
| `input`       | the federation's flake input that holds the pol source              |
| `npmDepsHash` | the hash of pol's npm dependencies (`[pol] npm_deps_hash`)          |
| `directory`   | the did:zu directory the hosts and the web pages use                |
| `cities`      | one entry per city on the machine, below                            |

Each city has `name`, `domain`, `hosts` (the domain and its aliases),
`port` and `relayPort`, `handles`, `keys` (the environment variables of the
host services it turned on, such as `DEEPSEEK_API_KEY`) and `layer`, the
pol configuration layer the compiler wrote for it (`http`, `did`, `records`,
`auth`, `cities` with `create`, `name`, `admit` and `appoint`, `garden`, and
one `disabled: false` patch per host service). `cclan node show <node>
--json` prints the same layers.

Per city the module adds:

- a system user and group `pol-<city>`, and `/var/lib/pol/<city>` as its
  `StateDirectory`, which holds the city's key file, records and DID data;
- `pol-<city>.service`: `node apps/cli/src/main.ts --profile host --patch
  <layer>` from the pol build, with the hardening of pol's own unit and the
  vars env file as `EnvironmentFile`;
- `pol-<city>-relay.service`: the iroh-relay release pinned to pol's
  version, on `relayPort`, as a `DynamicUser`;
- a Caddy site for `hosts`, mirroring pol's `locations.inc`; with `handles`
  also `*.<domain>`, served with on-demand certificates that a local ask
  endpoint (127.0.0.1:19999) allows only for one label under a city's
  domain, and redirected to `https://<domain>/@<name>`;
- `clan.core.state."pol-<city>"`, so `clan backups create` takes the data
  directory to the commons vault.

Vars generator `pol-<city>-keys` (only when `keys` is not empty): one
hidden prompt per key, asked once by `clan vars generate`; an empty answer
leaves that service off. It writes `env`, a secret owned by `pol-<city>`
with only the keys that were given. The city's did:zu key is not a var: the
host makes it on first start (`cities.create`) and keeps it in the data
directory; once `cclan city found` records the DID, `create` turns off.

The code comes from `inputs.${input}` built by `nix/pol/package.nix`
(the workshop apps and the web pages, with `VITE_DIRECTORY` set to
`directory`); `cclan.pol.package` overrides it for one machine.
`/etc/cclan/pol.json` lists the cities on the machine for people who ssh in.

## @cclan/portal

The federation's front door on one commons machine: `root` (a directory of
static files in the repository, such as the order wizard), `redirect`, or
`page` (a directory of cities rendered from the spec). Every shape publishes
`registry` at `/.well-known/cclan/registry.json` with
`Access-Control-Allow-Origin: *`; `api` proxies `/api/*` to the order
backend on that port.

## @cclan/app

Any OCI image: `image`, `port` and `hostname` (published through Caddy),
`env`, `secrets` (random values from clan vars), `prompts` (asked once,
kept encrypted), `volumes` (persisted under /var/lib/cclan and backed up),
`postgres` (a local database through clan's PostgreSQL module, exported as
`DATABASE_URL` and dumped before backups) and `cmd`.
