# CClan

CClan (Community Clan) deploys many communities to many servers, declaratively. Each community is a [pol](https://github.com/zuchiangmai/pol) V0.3 city with its own did:zu, its own domain and its own data, following the [Zu protocol](https://github.com/zuchiangmai/zu). Every order to found a city at [zuzalu.ink](https://zuzalu.ink) is one file in the repository, `cities/<subdomain>.toml`, and the federation's commons and shared machines are written in `cclan.toml`. `cclan` compiles these declarations into a native [clan](https://clan.lol/) inventory, and leaves installing systems, generating and keeping secrets (clan vars), updating machines, backups and networking to clan. Organizers can design their community in the browser, and operators can do everything from the command line.

```
cclan@zuzalu: ~ $ cclan

DESCRIPTION
  Many communities, one repository. Each community is a zuzalu.ink order in
  cities/<name>.toml and runs as its own pol V0.3 city, with its own DID,
  domain and data, on a shared machine or its own. cclan compiles the
  federation into clan; clan deploys it and keeps its keys in clan vars.

CREATE A COMMUNITY
    cclan web
    # => design it in the browser, or:
    cclan city new tokyo --name "Zuzalu Tokyo" --coordinator did:zu:... --write
    cclan up tokyo --write
    # => https://tokyo.zuzalu.ink

  The host makes the city's DID on first start and appoints the coordinator;
    cclan city found tokyo --write
    # => city did:zu:... is live
```

## Quick start

### Install and open

Three ways, the easiest first. Organizers who only want to design a city open the project's public website (GitHub Pages, publishing the output of `cclan site` from `.github/workflows/pages.yml`). It opens on a home page that explains cclan with pictures; meanwhile the browser downloads cclan and the example federation, about 4 MB, and a service worker keeps them, so the cclan button opens the terminal at once and later visits work offline. It just cannot deploy. Operators install the binary from the releases page with one command (Linux and macOS, amd64 and arm64, checked against SHA256SUMS). It carries the WebAssembly the web terminal needs, so the page `cclan web` opens works right after installing:

```bash
curl -fsSL https://raw.githubusercontent.com/zuchiangmai/CClan/main/install.sh | sh
```

While the repository is private, Releases and `install.sh` need a sign-in. With the GitHub CLI installed and `gh auth login` done, use the line below instead; the script then downloads through `gh` and checks SHA256SUMS the same way.

```bash
gh api repos/zuchiangmai/CClan/contents/install.sh -H 'Accept: application/vnd.github.raw' | sh
```

With Nix, run `nix run github:zuchiangmai/CClan -- web` (for a private repository, first add a line `access-tokens = github.com=<token>` to `~/.config/nix/nix.conf`; the token stays in your own configuration). The repository commits `flake.lock`, so toolchains download only once, and once Cachix is set up (`cachix use <cache name>`) even cclan itself is downloaded built. To verify every layer from source on a machine with Nix, see [getstarted.md](getstarted.md), which also shows how to serve the site from a NixOS machine of your own with `nixosModules.site`.

The release workflows are in `.github/workflows/`. `ci.yml` runs Go's checks and the WebAssembly build. `nix.yml` builds `.#cclan` and `.#site` with the committed `flake.lock` on Linux (x86_64, aarch64) and macOS on every PR and on `main`, validates the site module's Caddyfile on Linux, and pushes to a cache once the repository has the variable `CACHIX_NAME` and the secret `CACHIX_AUTH_TOKEN`. `release.yml` builds and publishes the binaries and the static site when a `v*` tag is pushed. `pages.yml` publishes the site when `main` changes (Pages must have GitHub Actions as its source in the repository's Settings, and private repositories need a paid plan for Pages). `.github/dependabot.yml` updates these actions to versions GitHub supports every month.

### Try it locally (Go only, no Nix or server)

On a copy of the example federation, turn a zuzalu.ink order into a city and see what CClan would make clan do. Every command that changes machines only shows its plan without `--write`:

```bash
go generate ./internal/cli     # compiles cclan to WebAssembly so cclan web runs it in the browser (optional)
go build -o /tmp/cclan ./cmd/cclan
cp -r examples/zuzalu /tmp/zuzalu && cd /tmp/zuzalu
```

```bash
/tmp/cclan web                 # design a community in the browser, with a terminal of the same commands beside it
/tmp/cclan city new --from <repo>/examples/orders/seoul.json --write
/tmp/cclan plan seoul
/tmp/cclan up seoul
/tmp/cclan city show seoul
```

`cclan web` listens only on 127.0.0.1, with a one-time token in its address. By default it only previews and runs read-only commands; `--allow-write` lets the page write city files, and `--allow-deploy` lets it deploy once the plan has been seen. `--grant tokyo:deploy` issues a token for a city's coordinators that reaches only that city. The left of the page is the "Design a community" form (name, domain, plan and apps, host services, how residents join, the coordinator's did:zu, hosting), which writes the matching `cclan city new` command as you type. The right is a pico-style terminal running the same cclan. After `go generate ./internal/cli` it is cclan itself compiled to WebAssembly, running in a Web Worker in the browser against a copy of the repository, and reading commands answer in tens of milliseconds. Writes, deploys, network access, and `clan machines list`, `clan vars check` or `git log` typed directly go to `cclan web`, which runs them locally and streams the output back to the terminal. The terminal has Tab completion (commands, flags with descriptions, city names, nodes, files), gray history suggestions, ctrl-r, pipes and `&&`. Typing `up tokyo --write` on the page shows the plan first, then asks for the city's name to confirm. The same files on a static site are a cclan that lives only in the browser and runs offline, behind a home page that introduces it (see section 2 of [docs/walkthrough.md](docs/walkthrough.md)). The fields of `examples/orders/seoul.json` are the ones zuzalu.ink's wizard sends; once zuzalu.ink is connected, its JSON just goes to `cclan city new --from -`.

### Your own federation (needs Nix)

```bash
go run ./cmd/cclan init zuzalu --domain zuzalu.ink --pol git+file://$HOME/src/pol --write
cd zuzalu && git init && git add -A && nix develop
```

Declare the commons' machines and a shared machine in `cclan.toml` (see `examples/zuzalu/cclan.toml`), and write pol's dependency hash in `[pol] npm_deps_hash` (without it, the first build fails and prints the right value). Then:

```bash
cclan city new tokyo --name "Zuzalu Tokyo" --coordinator did:zu:<coordinator> --services ai,stt --write
cclan plan tokyo
cclan up commons --install --write    # wipes and reinstalls the machines in cclan.toml
cclan up tokyo --write                # clan vars asks once for tokyo's API keys
cclan city found tokyo --write        # records the city DID the host made
```

Every command that changes something only shows its plan by default and runs with `--write`; every real action is a command printed on screen.

## What it does

**zuzalu.ink's "deploy" step becomes the machines' job.** The order JSON becomes the city's file directly. A shared city is placed by data center on a machine with room, and a dedicated city gets a machine of its own. `cclan/registry.json` is the contract with zuzalu.ink: `/api/check` answers whether a subdomain can be used from `taken` and `reserved`, and the progress page `/o/<id>` finds the city by `order` and shows `approved`, `deploying`, `ready` or `live`, all computed from facts in the repository.

**One machine, many cities.** In pol V0.3 one host process runs one city, so `@cclan/pol` starts a set of systemd units for every city on the same machine. `pol-<city>` reads the layer cclan generates with `--profile host --patch` (http port, data directory, directory server, the city's name, how residents join, the coordinators to appoint, the host services to turn on), and `pol-<city>-relay` is an iroh relay matching pol's lock. Each city has its own system user and its own `/var/lib/pol/<city>`, and cannot see another's data. Caddy gets certificates automatically for every city's domain and aliases, and cities with `handles` also serve residents' short names under `*.<domain>` with on-demand certificates.

**Keys are left to clan vars.** A city's did:zu key is generated by the pol host itself on first start and stays in the city's data directory, never passing through the repository. The API keys of the host services a city chooses (AI, transcription, image generation, social) are hidden prompts of the clan vars generator `pol-<city>-keys`: asked once, stored encrypted, and written at deploy time into an environment file only that city's user can read. Data directories are clan state, and `clan backups create` backs them up to the commons.

**Three layers of permission.** The federation's operators run the machines and the repository. A city's coordinators (the did:zu in `coordinators`) are appointed by the host when the city is founded, and run members and apps inside the city. Residents sign in to the city with their own did:zu. Operators do not touch a city's records, and coordinators never need to touch a server.

## For developers and agents

cclan assumes from the start that whoever types a command may be a script or an agent. `cclan --json` describes its whole command tree: flags, whether each command writes, where it connects and whether it waits for a person, plus exit codes and a data map. With `--json`, every command's stdout is exactly one JSON document; without `--write`, a command only ever previews and changes nothing. Exit code 3 means "a person is needed": used with `--no-input`, it tells an agent to stop and ask the operator to type the API keys in their own terminal. `--offline` keeps cclan entirely off the network. Keys pass only through clan vars, cclan knows only their names, and a city's did:zu private key is generated on the city's own machine. Details are in the "For scripts and agents" section of [docs/cli.md](docs/cli.md), in [docs/privacy.md](docs/privacy.md), and in [AGENTS.md](AGENTS.md), written for agents.

## Repository layout

| Path | Contents |
| --- | --- |
| `cmd/cclan`, `internal/` | The CLI: TOML parsing, spec and validation, the app and service catalog, the compiler (each city's pol layer), the interface to clan, probes, pico-style output, and the page of `cclan web` with the home page of `cclan site` |
| `nix/services/` | clanServices: `@cclan/base`, `@cclan/pol`, `@cclan/portal`, `@cclan/app` |
| `nix/site.nix` | `nixosModules.site`: the browser site served by Caddy from any NixOS machine |
| `nix/pol/` | The build of pol V0.3 (workshop apps and pages) and the iroh relay |
| `internal/scaffold/federation/` | The federation repository template, shared by `cclan init` and `nix flake init` |
| `examples/zuzalu/` | A complete example: the commons hub, the shared machine sg1, chiangmai with its own machine and handles, tokyo waiting to be founded, the open pop-up city lanna, the archived montenegro, and the generated `cclan/` |
| `tests/eval.sh` | Generates every var with the real clan and pol, checks every city's keys, and evaluates the complete NixOS system of every machine in the example; with `BUILD=1` it also builds pol and starts a city |
| `tests/pol-module.nix` | Needs no clan-core: with stubs for clan's options, evaluates the NixOS module of `@cclan/pol` with nixpkgs only, printing units, users, vars generators and Caddy's settings |
| `tests/pol-host.sh` | Hands a city's compiled layer to a real pol host (a pol checkout or the one Nix builds), founds the city with pol's local development directory, and checks the founding and both well-known endpoints |
| `tests/docker-eval.sh` | Runs `BUILD=1 tests/eval.sh` in Docker on a machine without Nix |
| `tests/web-shots.js`, `tests/home-images.py` | Retake the page's screenshots in `docs/img/web/`, and make the home page's pictures from them |
| `docs/` | The walkthrough, architecture, declaration reference, CLI reference, and data sovereignty and privacy |
| `AGENTS.md` | For agents that change cclan here, or use cclan to run things |

## Documentation

Every declaration key (spec version 3, and migrating from version 2) is in [docs/spec.md](docs/spec.md), and every command in [docs/cli.md](docs/cli.md). To run it from source on a machine with Nix, start with [getstarted.md](getstarted.md); [docs/walkthrough.md](docs/walkthrough.md) is a verification you can follow from start to finish. [docs/architecture.md](docs/architecture.md) records the design of the V0.2 (sibian-os) era, marking at the top what pol V0.3 has replaced; the layers, zuzalu.ink's flow and the mapping to clan's primitives still apply.

## Development and verification

`go test ./...` covers parsing, validation, compiling (the example's `cclan/` is a golden file, rewritten with `go test ./internal/compile -update`; the federation template's with `go test ./internal/scaffold -update`), life cycle, warnings, port allocation, the contents of each city's layer, plan impact analysis, the allow-list of `cclan web`, tokens, repository snapshots and the list of clan and git commands run on the host, the static site and its home page, and every command end to end. CI also runs `gofmt`, `go vet`, the example's `cclan check`, and cclan's WebAssembly build. `nix build .#cclan` runs the same tests while building. `nix-instantiate --eval --strict --json -E 'import ./tests/pol-module.nix {}'` needs only nixpkgs and evaluates what `@cclan/pol` looks like on the example's sg1 (`machine = "chiangmai-node"` switches to the dedicated machine). `tests/eval.sh` needs nix, clan and a pol checkout (`POL=~/src/pol`). It hands the example federation to the real clan-core: it generates every var and evaluates every machine to `system.build.toplevel`, deploying nothing, and confirms with `clan vars get` that every city's API keys went into clan vars; with `BUILD=1` it also builds pol with Nix and starts a city from the store. The full manual verification is in [docs/walkthrough.md](docs/walkthrough.md).

## License

MIT
