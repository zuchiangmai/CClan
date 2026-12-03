# CClan architecture

> **Sections 5 to 7, 9 and 13 of this document describe the nodes of V0.2 (sibian-os)**: `serve.py`, hub-data, transparency logs and federation witnesses, one server per city. Since pol V0.3 (spec version 3) all of this has changed. One pol host process runs one city, and cclan starts a host and an iroh relay for every city on the same machine, each with its own user and data directory. The city's did:zu is made by the host on first start, and `cclan city found` records it. Coordinators are the did:zu in `coordinators`, appointed by the host when it founds the city. The API keys of the host services a city chooses are clan vars prompts. Witnesses and log keys are no longer managed by cclan. Sections 1 to 4, section 8 (the mapping to clan's primitives) and sections 10 and 11 still apply. The details of the new design are in [spec.md](spec.md) and [../nix/services/README.md](../nix/services/README.md).

CClan (Community Clan) deploys many city-states (communities) to many servers, declaratively. One federation repository describes the whole network: `cclan.toml` holds the federation's commons and shared nodes, and each `cities/<name>.toml` is one zuzalu.ink order to found a city. CClan compiles them into a native [clan](https://clan.lol/) inventory, and leaves generating secrets, installing systems, updating machines, backups and networking to clan. This document explains what the design rests on, its layers, the reason for each decision, and how it maps to pol and clan.

## 1. Requirements read from three sites

**zuzalu.ink is the order desk, not the city itself.** Its home page and its `/new` wizard (`catalog.js`, `new.js`) are clear about it. An organizer fills in the community's name, a subdomain (`/api/check?sub=` checks live whether it is taken or reserved), a one-line introduction and the main language; chooses a plan (gathering for event communities, village for residencies, minimal, or adding and removing apps by hand); chooses hosting (a shared node, several communities on one machine, or a dedicated server, one community per machine) and a data center; gives the founder's identity number (64 hex characters, or "fill in after deployment"); leaves a contact; and submits. The progress page `/o/<id>` shows submitted, approved, deploying, waiting to be founded, and live in turn. The home page's "three steps to go live" spell out who does what: the organizer configures, **the host deploys declaratively with NixOS and clan**, and the organizer opens the community's address and founds the city in the embassy with their own hands. CClan automates the second step.

**zuchiangmai.com is a pol node.** Its `/.well-known/sibian` and `/_node` answer plainly: `software.name` is pol, `door.home` is the 4Seas city (Zuzalu ChiangMai, 58 residents), the canonical address is `zuchiangmai.com`, and `pol.4seas.xyz` and `sibian-os.exe.xyz` are aliases. The source is in `~/src/sibian-os`: a node is `serve.py` with the `server/` package beside it, pages built by Vite, an iroh relay, Caddy in front, and the data directory `~/hub-data`. Today it is installed imperatively on Debian by `scripts/node/setup.sh`, with the release process written in `CLAUDE.md`: release only commits on `rad/main`, check whether someone else has just deployed, back up by hand, rsync, smoke test.

That overturned the premise of the previous design. Unable to open these two sites, it had inferred from public repositories that zuzalu.ink was an AT Protocol network and pol.4seas.xyz a PDS, and was designed around PDSes, a PLC directory and handles. In fact a city's identity is every person's own Ed25519 key (`did:webvh`), a city is a `polis/found` record signed by its founder, and servers only store signed records for people without owning them. So this version replaced the domain model with pol's nodes entirely.

**clan.lol is the foundation of every deploy.** A unified inventory, secrets generated and encrypted automatically (vars), services installed like apps (clanServices), automatic backups, peer-to-peer networking, and installing over an existing system through SSH. CClan builds nothing of its own here; it only translates the language of cities into the language of clan.

**pico.sh is how the interaction looks.** A man-page-like description (DESCRIPTION, links in brackets), one command and one result ("rsync and you're live"), all done in a terminal.

## 2. Terms

| Term | Meaning |
| --- | --- |
| Federation | A network and its commons, such as Zuzalu, with the domain `zuzalu.ink` |
| Commons | Machines and services the federation runs itself: the order desk (portal and registry), the backup vault, monitoring, the mesh |
| Node | A pol server: `serve.py`, pages, an iroh relay, Caddy, `hub-data` |
| Shared node | `[nodes.<name>]` in `cclan.toml`, on a commons machine, holding several cities; its own domain is the "door" (`base.txt`) |
| Dedicated node | `[node]` in a city file, on the city's own machine; the domain belongs to the city (`home.txt`) |
| Peer node | `[peers.<name>]`: pol nodes not managed in this repository that witness each other (such as the ones still running on exe.dev) |
| City | One order: name, subdomain, apps, hosting, founder; permanent or pop-up |
| City number | The fingerprint of a founded city (the SHA-256 of its `polis/found` record), recorded by `cclan city found` |
| Identity number | A person's 64-hex identity; it must be in `founders.txt` to found a city on a node |
| Operator | Someone who can log in to every machine and decrypt every secret (the host) |
| Steward | Someone who can log in only to a city's own machines and decrypt only its secrets (dedicated cities only) |

**On the word.** pol comes from polis. In ancient Greek (πόλις) the word first meant the citadel on the height, and only later the community of a city's citizens; the English "city" went the opposite way, from a body of people to a place. CClan's documentation follows pol's usage: a city is a community of citizens (an order, a `cities/<name>.toml`), and nodes and domains are where it lives. `city` in commands and settings means the former.

## 3. Layers

```
  ┌──────────────────────────────────────────────────────────────────┐
  │ L5  zuzalu.ink        order wizard, /api/check, /o/<id> progress │  organizers
  ├──────────────────────────────────────────────────────────────────┤
  │ L4  cclan CLI         city new --from / up / city found / status │  operators and CI
  ├──────────────────────────────────────────────────────────────────┤
  │ L3  declarations      cclan.toml + cities/*.toml                 │  the one source of truth, in git
  ├──────────────────────────────────────────────────────────────────┤
  │ L2  compiled          cclan/clan.json  registry.json  dns.txt    │  deterministic output, in git
  ├──────────────────────────────────────────────────────────────────┤
  │ L1  clan              inventory, vars, machines install/update,  │  the engine that does the work
  │                       borgbackup, monitoring, sshd, iroh, mesh   │
  │     @cclan/sibian     serve.py, pages, iroh-relay, Caddy, data   │
  ├──────────────────────────────────────────────────────────────────┤
  │ L0  NixOS             any cloud or bare metal, via nixos-anywhere│
  └──────────────────────────────────────────────────────────────────┘
```

The most important line runs between L2 and L1. CClan only produces plain JSON, imported by the federation repository's `clan.nix`; everything about deploying after that is clan's business. Every action that changes the outside world is a command printed on screen, which users can copy and run again themselves. The contract between L5 and L3 is `registry.json`: zuzalu.ink reads it to answer whether a subdomain is free and to show an order's progress, and CClan never needs zuzalu.ink's backend code.

## 4. From order to founding: automating zuzalu.ink's flow

The five states of zuzalu.ink correspond one to one with facts computable from the repository, so the registry is deterministic and nobody has to change a state by hand:

| Progress page | CClan stage | Decided by | Who moves it on |
| --- | --- | --- | --- |
| Submitted | (PR) | The order became a PR adding `cities/<subdomain>.toml` | A reviewer merges |
| Approved | `approved` | The file is on main, but there is no node to deploy to yet (a dedicated city has not declared its machine) | An operator adds the machine |
| Deploying | `deploying` | clan has not installed the node's machine yet (no `installedAt` in `inventory.json`) | `cclan up --install --write` |
| Waiting to be founded | `ready` | The node runs, but the city number is not recorded yet | The organizer founds the city; `cclan city found` |
| Live | `live` | The city file has an `id` (city number) | — |

**Submitting.** The JSON the wizard sends is the input of `cclan city new --from`, field by field (`sub` is the file name and subdomain, `name` the display name, then `plan`/`apps`, `hosting`, `region`, `founder`/`later`, `contact`, `note`). `cclan city new --from <order.json> --write` writes the city file (it can also read standard input); CI runs `cclan check`, and reviewers look at `cclan plan --against origin/main`. Before writing, the CLI validates the whole federation with the new file: the subdomain rule (3 to 30 lowercase letters, digits and single dashes, the same as the wizard), the `reserved` list, domain clashes with other cities, nodes and aliases, whether the apps are in the catalog, and the identity number's format.

**Placing.** A shared city is placed on a node in the data center it chose (`region`) that has room (`capacity`), the one with the fewest cities, or on the one `--node` names. The placement is written into the file (`hosting.node = "sg1"`). The compiler never places anything implicitly, so the diff always says where a city lives.

**Deploying.** `cclan up tokyo --write` deploys the shared node tokyo lives on: Caddy gains a virtual host `tokyo.zuzalu.ink`, and `founders.txt` gains a line with the organizer's identity number. It also updates the portal's machine, because the registry it publishes has gained a city and zuzalu.ink's progress page reads the stage there; the portal's machine is only updated, never installed because of this. A dedicated city first gets a new machine with `--install`. On a machine just installed from scratch, the log keys and `installedAt` exist only after installation, so run `cclan up --write` once more after it reboots: the new stage is published, and the other nodes start witnessing it.

**Founding.** Only the organizer can found the city, because the founding record must be signed with the organizer's key, which CClan cannot and should not have. `cclan city show` and the end of `up` print the handover: open the city's address and sign in with your own account; Embassy › Found a city; Embassy › Council › The city's foundation › Servers › add the city's own address (this signs a `polis/home`, by which the node knows which city this domain belongs to, and by which residents' records reach this machine). Then `cclan city found tokyo --write` first asks the city's domain for `/hub/_door` and records the city number if it is recognized; if not yet, it runs `sibian-cities` on the node over ssh, lists the `polis/found` records whose signatures verify, and finds this city by `founders`. Once the city number is recorded, the next `cclan up` writes it into a dedicated node's `home.txt` (a newcomer without a city who opens this domain lands in this city; on a shared node only the city `home` points to is written), and removes the organizer from `founders.txt`: the right to found is used once. The same `up` updates the portal too, and the city's stage in the registry becomes `live`.

**Filling in after deployment.** The wizard allows leaving out the identity number. The city's stage then stays at `ready`, and the first hint of `cclan city show` is `cclan city founder <city> <identity number> --write`.

## 5. What a node is on NixOS

`@cclan/sibian` writes what `setup.sh` and `install.sh` did as NixOS configuration:

- **Code**: pol is an input of the federation flake (by default `github:zuchiangmai/pol`; `git+file://` can point at a local checkout). `nix/sibian/package.nix` runs `npm run build` with `buildNpmPackage`, and the npm dependencies are downloaded by `fetchNpmDeps` from `package-lock.json`, including the Linux native binaries of rollup and esbuild (`importNpmLock` skips these platform-optional packages, and Vite then fails in a real build, so it is not used). The dependency hash is in `[sibian] npm_deps_hash` of `cclan.toml`; when pol changes its dependencies, the build fails and prints the new hash to copy back. The output has the same layout as a node: `serve.py` beside `server/`, the pages in `site/`, and `scripts/node/` where it is in the repository (`audit.py` imports `server/` from two levels up). `nix flake update pol` moves every node to the new version on its next `cclan up`; rolling back is NixOS's previous generation, not a hand-made `cp -al` backup.
- **Service**: `sibian.service` is `Type=notify` (`serve.py` sends `READY=1` only after reading its data) and keeps every hardening option of `site.service`; `SIBIAN_SITE` points at the pages in the store, with `--keep /var/lib/sibian/hub-data`. The iroh relay's version is read from pol's `wasm/near/Cargo.toml`; the official static release is downloaded and checked against the same SHA-256 values hard-coded in `install.sh`. Caddy is the only program listening on 80/443, with one virtual host for the node's domain and for every city's domain and alias; its defaults are exactly what `serve.py` needs (WebSockets passed through, no timeout on long polling).
- **The operator files in hub-data**: before start, `prepare.py` writes `base.txt`, `home.txt`, `founders.txt`, `reserved.txt`, `blocked.txt`, `ai.txt`, `stt.txt`, `pages.txt`, `tlog/witnesses.json`, `tlog/watch.json` and the server's own API keys from the configuration, and deletes those the spec does not have. Records, sites, recordings, city keys and log leaves are never touched; they belong to whoever signed them. The only file not overwritten is `tlog/log.json`: one is put there from clan vars only when there is none yet.
- **Backups**: `hub-data` is registered as `clan.core.state.sibian` and sent to the commons' vault nightly through borgbackup.
- **Tools**: nodes have `sibian-cities` (the cities founded on this machine), `sibian-status` and `sibian-audit` (pol's own `status.py` and `audit.py`).

## 6. Log chains and federation witnesses

Every pol node has a transparency log (`server/tlog.py`, following RFC 6962 and C2SP's signed-note, tlog-checkpoint and tlog-witness) and can ask other servers to cosign its checkpoints. If a server showed different histories to different people, a witness would cosign only one of them, so a fork cannot hide. Today both live nodes have 0 witnesses (`witnesses: []` in `/log/key`), because operators must write witnesses into `witnesses.json` and `watch.json` one machine at a time, or wait for the coordinators of two cities to establish relations.

CClan makes it the federation's default: **every node witnesses every other node and every peer node, and asks them to witness it**, and every node requires `witness.quorum` cosignatures. The key to this is that the log's keys exist before the node starts. The clan vars generator `sibian-log` generates `log.json` (secret) and `log.vkey` and `witness.vkey` (public, committed in `vars/per-machine/<machine>/sibian-log/`) with exactly the same formula as `tlog.py`. The compiler reads these public values and compiles every node's witness list into the other nodes' settings. After a new node's first `clan vars generate`, `cclan up` compiles once more, so every node knows the newcomer before switching. pol itself recognizes this path: `tlog_open` in `server/tlog.py` says a deployer may write the keys before the first boot ("clan's vars"); a `log.json` without `opened`, with no leaves on disk yet, opens as usual, and `opened` is recorded once the first leaf is on disk. In the Docker verification every node starts `serve.py` from the Nix store with the `log.json` clan vars really generated: `/log/key` is exactly the key public in vars, and two nodes cosign each other's checkpoints within seconds (see section 12).

A log's origin can never change once set; a changed origin is another log. So the generator's `validation` binds only the origin, `cclan doctor` reports an error when the spec's `log_origin` and the key in vars disagree, and `cclan status` reports `mismatch` when a node's actual `/log/key` and vars disagree.

## 7. Moving existing nodes in

4Seas runs today on a virtual machine at exe.dev, with the log origin `sibian-os.exe.xyz/log` and over fifteen thousand leaves already. Moving it into clan must not turn it into a new log:

1. Write `log_origin = "sibian-os.exe.xyz/log"` and `import = "sibian-os.exe.xyz"` in the city file (as the example's `chiangmai.toml` does).
2. `cclan up chiangmai --install --write` installs the new machine.
3. `cclan node import chiangmai --write` reads the old node's `tlog/log.json` over ssh, computes the vkeys in Go with the same formula and checks the origin, and puts the three values into clan vars; it stops `serve.py` on the new node, moves `hub-data` with tar over ssh, and starts it again.
4. Point the domain at the new machine (`cclan dns`), then `cclan gen --write && cclan up --write`: from then on the other nodes witness this old log.

## 8. Mapping to clan's primitives

| CClan concept | clan mechanism |
| --- | --- |
| Federation | `meta.name`, `meta.domain` = `infra_domain` (machines are `<machine>.<infra_domain>`) |
| Machine | `inventory.machines.<id>`: commons `<federation>-<machine>`, cities `<city>-<machine>`; tags `cclan`, `cclan-commons`/`cclan-city`, `city-<city>`, `cclan-node`, `provider-*`, `region-*` |
| Node | One `@cclan/sibian` instance `cclan-sibian`, role `node`, one setting per node machine |
| Log keys | vars generator `sibian-log`: secret `log.json`, public `log.vkey` and `witness.vkey` |
| The server's AI keys | vars generator `sibian-keys`, prompted once and stored encrypted (cities usually configure their own in the embassy) |
| Order desk and registry | `@cclan/portal`: a static site or a directory page, publishing `/.well-known/cclan/registry.json`, optionally sending `/api/*` to the order backend |
| SSH for operators and stewards | clan-core `sshd`: operators at the role level, stewards in `tags."city-<city>"` |
| Who can decrypt secrets | `vars.settings.recipients.hosts.<machine>` = operators plus the city's stewards |
| Deploy target | `deploy.targetHost`, clan-core `internet`; machines without a public address go through `p2p-ssh-iroh` |
| Backups and monitoring | clan-core `borgbackup` and `monitoring`; `hub-data` is `clan.core.state` |

What CClan really adds on top of clan is only three things: the domain model of cities and nodes with their life cycle, multi-tenancy rules cut by city, and the federation-wide witness topology.

## 9. Multi-tenancy

A shared node is a commons machine that only operators can log in to and decrypt. A city's residents and coordinators have nothing to do with the machine; their permissions are all in signed records, worked out by `serve.py` itself from those records. A dedicated city can have stewards. A steward's SSH key goes only to that city's machines through per-tag settings, and the same key is the age recipient of those machines' secrets, so a steward of 4Seas gets no secret of any shared node or other city. The tag prefixes `cclan`, `city-`, `node-`, `region-` and `provider-` are reserved for the compiler, and city files cannot add them.

Multi-tenancy also has a boundary that comes from pol itself: **one server belongs to one city**. `home.txt` says which city a server belongs to, and only that city's residents (plus the visas it has not yet claimed) can publish gardens and code sites, take short names and fetch link cards on it (`hosts_home` and `lives_home` in `server/city.py`, enforced by `hub.py`, `did.py`, `link.py` and `podplat.py`); a server without `home.txt` gives these to no one. Records, events, joining and witnessing are not affected. So on a shared node only the city `[nodes.<name>] home` points at has gardens; when other cities choose `garden`, `cclan check` warns city by city and suggests making it the node's home or giving it a dedicated node. This is a question pol's multi-city architecture has not answered yet (how one server can keep gardens and short names for several cities at once); CClan only states it clearly and does not work around it.

## 10. Why "a compiler plus a conductor"

Plans must be reviewable. The output contains nothing that depends on time (a pop-up city's phase is computed when the CLI runs, and the registry only carries the window), so the `git diff` after `cclan gen --write` is the exact change at the level of clan. City files must be readable and writable by people who do not write Nix: TOML with comments, a parser of its own that remembers line numbers, errors that always point at `cities/tokyo.toml:12`, and misspelled keys answered with the right name. The output is entirely native to clan: `clan.nix` imports it in one line, and people can still write anything clan understands below it (for example running another branch of pol on one node: `cclan.sibian.package = inputs.cclan.lib.sibian pkgs inputs.sibian-next`).

`cclan plan` analyzes impact exactly. `@cclan/sibian` reads only the local machine's settings, so only machines whose settings really changed need a new deploy. Adding a city to a shared node affects only that node (Caddy and founders.txt) and the portal (the registry); adding a new node affects every node, because every node's witness list gains one, which is exactly the intent.

## 11. Operations

- `cclan status`: each node's `/_node` (which `serve.py` runs, compared with the code fingerprint computed from the pol version the flake locks; uptime, log size, the number of witnesses read and the number expected), `/log/key` (whether it is the key in vars), `/log/checkpoint?cosigned=1` (how many cosignatures the latest checkpoint really has: witnesses in the settings do not mean they are cosigning, and only this shows federation witnessing at work), `/hub/_door` for every domain of every city (whether it is the city in the records), and days left on certificates. It exits with 1 on any failure, so it can go in cron.
- `cclan audit`: runs pol's own `audit.py` from a local pol checkout against every node, with `--tag polis:<first 16 of the city number>` for every founded city: checkpoint signatures, the whole Merkle tree, every witness's cosignature, consistency with the last audit, and that every city's records are all in the log. It trusts no node, including the ones CClan deployed itself.
- `cclan doctor`: the toolchain, identity, whether the flake has `cclan` and `pol` inputs, whether the locked pol version is on `rad/main` (pol's rule: release only commits pushed to `rad/main`), and whether the log origin has drifted.
- `cclan up` refuses to run when the local branch is behind its upstream: two operators deploying from different checkouts would overwrite each other, and the repository is the one place that has to agree. This is the declarative version of pol's rule "look at what others did before releasing".
- `cclan sunset`: once a pop-up city has closed, it counts residents (residents' visas, badges and gardens are signed records in their own hands), backs up the node one last time, marks the city archived, and regenerates. On a shared node its domain is removed from Caddy and its records stay where they are; sister cities' servers already keep a mirror of it.

## 12. Verification

The Go part depends only on the standard library. `go test ./...` covers TOML parsing, spec validation (every kind of error asserts its file and line), warnings, compiled output (`examples/zuzalu/cclan/` and the federation template's `cclan/` are golden files), life cycle and stage, the witness topology, plan impact analysis (including a city bringing the portal along), and every command end to end (with a recorder in place of clan and ssh, and fake HTTP in place of the network, including the cosignature count of `status`). The `node import` test uses a real `log.json` generated by `logkey.py` to assert that the vkey computed in Go equals `tlog.py`'s.

Every assumption CClan makes about pol was checked against the source on `rad/main`: the fields of `log.json` and the `opened` rule, the formats of `witnesses.json` and `watch.json`, `/log/key`, `/_node` and the `code_rev` formula, `/hub/_door`, `fingerprint` and `intact` in `record.py`, the meaning of every operator file in hub-data, `serve.py`'s arguments and `SIBIAN_*` environment variables, the hardening of `site.service`, and the iroh relay's version and SHA-256. Every `clan` command CClan assembles (`vars generate`, `vars get`, `vars set`, `machines init-hardware-config`, `templates apply disk`, `machines install`, `machines update`, `backups create`, `ssh`) was checked against the current clan-cli's arguments, and `installedAt` is indeed what `clan machines install` writes into `inventory.json`.

`tests/eval.sh` hands the example federation to the real clan-core: with a pol commit as input, it runs every vars generator, evaluates every machine to `system.build.toplevel`, and prints each machine's root authorized keys, the `serve.py` start command and Caddy's virtual hosts. With `BUILD=1` it goes on to run things: it builds pol (`npm run build`) and the iroh relay, starts every node of the example as a real machine would (the `log.json` clan vars generated, the hub-data `prepare.py` wrote, `serve.py` from the Nix store, with witness addresses replaced by 127.0.0.1), checks that each node's `/log/key` is the key public in vars, waits until each node's latest checkpoint has the cosignatures it requires, then audits every node with the packaged `audit.py` and reads its hub-data with `sibian-cities`. `tests/docker-eval.sh` does the same in Docker on a machine without Nix, testing pol's `rad/main` by default.

The state of the Docker verification: all three machines of the example evaluate to complete NixOS systems; the build-and-run part does not pass yet (see section 7 of the walkthrough), so nodes cosigning each other is so far only designed and unit tested, not measured.

## 13. Known limits and next steps

- The example's city numbers, founders and log keys are public data; machine addresses and tokyo's identity number are made up.
- One pol server belongs to one city (section 9): on a shared node only the `home` city can publish gardens and code sites and take short names; other cities that choose `garden` cannot use it, and `cclan check` warns. Letting several cities really share one server needs pol's own multi-city design.
- The apps a city chooses (`plan`, `apps`) only go into the registry for now; pol's server has no interface yet to read "which apps to install by default", so coordinators install them from the market after founding. Once pol offers one (such as an `apps.txt`), `prepare.py` only needs to write one more file.
- pol's "city-only server" (`setup.sh --city-only` and `app.txt`: no pages, no iroh relay, the home page sent elsewhere) is not modeled by CClan yet; every node is a full node.
- The ssh fallback of `cclan city found` needs a machine with a public address; for machines reachable only through iroh, use `--id`.
- No `clan machines install` has been run on a real server yet; nodes cosigning each other was verified in Docker over 127.0.0.1, not over the public internet, DNS and Caddy's certificates.
- The most valuable next step is a pico-style SSH entrance: let zuzalu.ink's backend (or organizers themselves) submit an order with `ssh apply.zuzalu.ink new < order.json`, have the server write the file with `cclan city new --from -` and open a PR, and leave zuzalu.ink's "deploying" to machines as well.
