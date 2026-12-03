# Getting started with cclan

cclan has three ways in, each needing more than the last. Organizers who only want to design a city open the website and install nothing. Operators who manage machines install one binary and run `cclan web` and the command line. People who want to change cclan, or to verify every layer, build it from source on Linux or macOS with Nix and follow the steps from section 1 on: sections 1 to 3 need only Nix, section 4 needs a pol checkout, section 5 needs clan, and only section 6 reaches real machines. You can stop after any section; what earlier sections verified stays verified. What every part of the page should look like, with screenshots, is in [docs/walkthrough.md](docs/walkthrough.md); every command is described in [docs/cli.md](docs/cli.md); where data lives and who can read it is in [docs/privacy.md](docs/privacy.md).

## Open the website, install nothing

Every time `main` changes, the `pages` workflow of GitHub Actions builds a static site with `cclan site` and publishes it to GitHub Pages (for this repository, `https://kurtpan666.github.io/CClan/`). The site opens on a home page that explains what cclan does, with pictures and a diagram. While you read, the browser downloads cclan (compiled to WebAssembly, about 4 MB) and the example federation in the background, and a service worker keeps them. Press the cclan button and the terminal and form open at once; later visits start almost immediately, also offline. The terminal's status line says `cclan 0.3.0 in this browser · WebAssembly · ready in ... ms · offline`, and the top right says `in this browser only`.

The form on the left designs a city, and the right is the real cclan's terminal: `city ls`, `city show tokyo`, `plan` and `up tokyo` all run in the browser and answer in about ten milliseconds. `city new ... --write` writes into the browser's own file system, kept in IndexedDB, so it survives a reload; `download` packs the whole federation as a `.tar` to hand to an operator. `Open folder`, or dragging a folder onto the terminal, loads a federation from your computer. clan and Nix cannot run in a browser, but their reading commands can be typed all the same: the browser's cclan answers `clan machines list`, `clan vars check zuzalu-sg1` and `nix flake metadata` from the federation's files. Commands that build or deploy, such as `clan machines update` and `nix build`, say where they run and list the commands to type on a computer with Nix. The site's cclan runs with `--offline` and deploys nothing.

The site is published only once Settings, Pages of the repository has GitHub Actions as its source. For a private repository, GitHub offers Pages only on paid plans.

The same site can live on a domain of the federation's own, such as `cclan.zuzalu.ink`, independent of GitHub. The flake provides a NixOS module, `nixosModules.site`. Any NixOS machine (managed by clan or not) that imports it has Caddy serve the output of `cclan site` on the given domain, with an automatic certificate. Add to that machine's configuration:

```nix
imports = [ inputs.cclan.nixosModules.site ];
services.cclan-site = { enable = true; hostName = "cclan.zuzalu.ink"; };
```

`inputs.cclan` is this repository (`github:kurtpan666/CClan`) as an input of the configuration's flake. Point the domain's A record (and AAAA, with IPv6) at the machine, open ports 80 and 443, and deploy as usual; for a clan machine that is `clan machines update <machine>`. The site runs entirely in the visitor's browser: the machine runs no commands for it, holds no keys and keeps no state, so it does not interfere with the machine's other services. The default site carries the example federation, and `services.cclan-site.package` can be a site made from your own federation instead. The module has every visit check the server for a new version, and a new `sw.js` switches visitors to the new site on their next visit. `site-caddy` in `nix flake check` validates the Caddy configuration it writes.

## Install cclan

Pushing a tag such as `v0.3.0` has the `release` workflow build four binaries, for Linux and macOS on amd64 and arm64, and publish them on Releases with an archive of the static site and `SHA256SUMS`. Each binary is about 14 MB and already carries the WebAssembly, so the page `cclan web` opens works at once. The install script checks `SHA256SUMS` and refuses on a mismatch, and installs to `~/.local/bin` by default:

```bash
curl -fsSL https://raw.githubusercontent.com/kurtpan666/CClan/main/install.sh | sh
```

While the repository is private, anonymous downloads cannot reach the script or the Releases. Install the GitHub CLI and sign in (`gh auth login`), then use the line below instead; the script sees the signed-in `gh` and downloads through `gh release download`, checking the checksums the same way:

```bash
gh api repos/kurtpan666/CClan/contents/install.sh -H 'Accept: application/vnd.github.raw' | sh
```

`CCLAN_RELEASE=v0.3.0` picks a version, `CCLAN_BIN` the install location, and `CCLAN_BASE` a mirror holding the same files (for example when GitHub is slow to reach).

With Nix there is nothing to install: `nix run github:kurtpan666/CClan -- web`. For Nix to fetch a private repository with a token, add a line `access-tokens = github.com=<token>` to your own `~/.config/nix/nix.conf`; the token stays in your own configuration. Once the project has Cachix set up (see the last section), trust that cache once and `nix run` downloads the built cclan instead of compiling it locally:

```bash
nix run nixpkgs#cachix -- use <cache name>
```

`cachix use` writes the cache's address and public key into Nix's configuration; on a multi-user Nix install, you need to be one of the `trusted-users`, or run it with sudo.

## 0. Prepare Nix and the repository

From here on, cclan is built from source. cclan's flake needs Nix's two experimental features `nix-command` and `flakes`. If they are not on yet in your `~/.config/nix/nix.conf` or `/etc/nix/nix.conf`, write them there, or turn them on just for this shell; every command below assumes they are on:

```bash
export NIX_CONFIG="experimental-features = nix-command flakes"
```

```bash
git clone https://github.com/kurtpan666/CClan.git && cd CClan
```

To clone a private repository, sign in first: `gh repo clone kurtpan666/CClan` after `gh auth login`, or clone `git@github.com:kurtpan666/CClan.git` with an SSH key registered on GitHub.

The repository commits `flake.lock`, which pins nixpkgs to one version. Everyone builds with the same nixpkgs, so toolchains such as the Go compiler and stdenv download only once on your machine (a little over two hundred MB compressed, about 1.5 GiB unpacked in `/nix/store`). Every later build and `nix develop` uses that copy in the store, until someone deliberately runs `nix flake update` to change the version.

If your network cannot reach github.com, nixpkgs can come from NixOS's own servers at the same version, without changing the lock file. Write it as an array, which works the same in bash and zsh, and add `"${O[@]}"` after each `nix` command:

```bash
O=(--override-input nixpkgs https://releases.nixos.org/nixos/unstable/nixos-27.05pre1133805.c555305170f8/nixexprs.tar.xz --no-write-lock-file)
```

```bash
nix build "${O[@]}" .#cclan
```

Do not write it as one string used as `$O`: zsh does not split unquoted variables on spaces, so nix takes the whole string as one flag and reports `unrecognised flag`.

## 1. Build cclan with Nix

```bash
nix build .#cclan
```

This builds cclan with `buildGoModule` from `nix/package.nix`. Before building, it runs `internal/cli/web/build.sh`, which compiles cclan once more to WebAssembly, gzips it into `cclan.wasm.gz` and copies `wasm_exec.js` from Go's toolchain, so the cclan Nix builds carries everything the web terminal needs. The build runs the whole `go test` suite and takes a minute or two the first time; while the source is unchanged, Nix takes it from the store afterwards. On success, the repository root has a `result` link (ignored by `.gitignore`):

```bash
./result/bin/cclan version
```

It should print `cclan 0.3.0`. Then let it check the example federation:

```bash
./result/bin/cclan -C examples/zuzalu check
```

On success the first line is `ok  zuzalu: 4 cities, 2 nodes, 3 machines, 9 clan instances`, followed by a warning that `lanna` has no coordinator, left there on purpose by the example. To avoid the `result` link, `nix run . -- -C examples/zuzalu check` does the same. `nix build .#site` makes the same static site as on GitHub Pages.

To change the code, `nix develop` gives you a shell with Go and gopls. In it, first run `go generate ./internal/cli` to make the WebAssembly (the two files it makes are not in git); after that `go run ./cmd/cclan` can stand in for `./result/bin/cclan`. Without that step, `cclan web` falls back to running every command on the server. The checks to pass before committing are the same as CI's and are listed in [AGENTS.md](AGENTS.md): no output from `gofmt -l .`, `go vet ./...`, `go test ./...`, the example's `check`, and `GOOS=js GOARCH=wasm go vet ./cmd/cclan ./internal/...`. After changing the page, retake the screenshots in `docs/img/web/` with `tests/web-shots.js`, and the home page's pictures with `tests/home-images.py`.

## 2. Run cclan in the browser

`cclan web` opens a page on the federation repository you point it at, so first copy the example, so the cities you write from the page do not dirty the example in the repository. Make it a git repository, so `git log` and `git status` in the terminal have something to show:

```bash
cp -r examples/zuzalu /tmp/zuzalu && git -C /tmp/zuzalu init -q && git -C /tmp/zuzalu add -A && git -C /tmp/zuzalu -c user.name=me -c user.email=me@localhost commit -qm start
```

```bash
./result/bin/cclan -C /tmp/zuzalu web
```

It listens only on 127.0.0.1 and prints an address with a `#t=` token; open it. The token differs every start and lives only in the address's fragment, which is never sent over the network. The status line says `cclan 0.3.0 in this browser · WebAssembly · ready in ... · host: 127.0.0.1:8484`: a Web Worker in the browser has loaded cclan and runs it against a copy of the repository (without `.git` and without any key in `vars/`). Reading commands such as `node ls`, `city show tokyo` and `plan` run in the browser and are marked `browser` on the right. Commands that write or connect to the network, as well as `git log`, `clan machines list`, `clan vars check` and `nix --version`, go to `cclan web`, which runs them on your computer and streams the output back; they are marked `host`. Other reading commands the local clan does not run (such as `clan vars list zuzalu-sg1` and `nix flake metadata`) are answered by the browser's cclan from the federation's files. Tab completes commands, flags, city names, machines and files; ctrl-r searches history; `help` lists the terminal's own built-ins; and `clan --help` lists what clan can do here.

The default page is read-only, and `city new ... --write` is refused. To really write a city from the form, restart with `--allow-write`; to try deploys, add `--allow-deploy`. Deploys really change machines, so leave that for section 6.

The same page can become a static site, the kind in the first section. `cclan site` writes the home page, the terminal page, the WebAssembly, a service worker and the federation (`seed.json`) into a directory. As with every command that changes something, first look at what it would write without `--write`:

```bash
./result/bin/cclan -C examples/zuzalu site /tmp/site
```

```bash
./result/bin/cclan -C examples/zuzalu site /tmp/site --write && python3 -m http.server -d /tmp/site 8000
```

Open http://localhost:8000 . The home page appears first; when the dot beside the cclan button turns green and says `cclan is ready, also offline`, the service worker has everything. From then on, even with `http.server` stopped or the network off, the page opens and `city ls` and `clan machines list` run. `seed.json` leaves out `.git`, `vars/` and every city's `contact` (which is for operators only), and the preview's last line says how many contacts were left out. Everything else becomes public with the site; use `--empty` for a federation you do not want to publish.

## 3. Evaluate pol's NixOS module

This step needs only nixpkgs, not clan and not pol's source (a stand-in replaces pol's package). It shows what the NixOS module `@cclan/pol` generates on the example's sg1 machine:

```bash
nix-instantiate --eval --strict --json -I nixpkgs=https://channels.nixos.org/nixos-unstable/nixexprs.tar.xz -E 'import ./tests/pol-module.nix {}'
```

If `NIX_PATH` already has `nixpkgs`, leave out the `-I` part. Within seconds it prints a JSON document with `caddy` (Caddy's settings for each domain; for example `lanna.zuzalu.ink` proxies `/.well-known/*` to the city's host port), each city's systemd units, and the names of the vars generators. Complete JSON without evaluation errors is a pass.

## 4. Start a city with the real pol

This step needs a checkout of pol V0.3 with its npm dependencies installed. It is expected at `~/src/pol`; point `POL` elsewhere if needed. Node and npm can come from Nix:

```bash
git clone https://github.com/zuchiangmai/pol ~/src/pol
```

```bash
nix shell nixpkgs#nodejs -c sh -c 'cd ~/src/pol && npm ci'
```

```bash
nix shell nixpkgs#nodejs -c tests/pol-host.sh tokyo
```

`tests/pol-host.sh` reads the layer cclan compiled for tokyo and starts a real pol host locally the same way `pol-tokyo.service` does on a machine. Only the data directory and ports move to a temporary directory, and the did:zu directory becomes pol's own local-only development directory, so nothing is registered with https://plc.zuzalu.ink. It checks that the host made the city's DID and that `/.well-known/pol-city` and `/.well-known/zu-svc` answer, and ends by printing two `ok` lines. `HOLD=1` keeps the host running until you press ctrl-c, so you can open it in a browser meanwhile; use `PORT=` if the port is taken. Without API keys, the AI and transcription services are open only to coordinators, as expected. What the output looks like is in section 7 of the walkthrough.

## 5. Hand it to the real clan-core

This step answers whether the real clan-core can evaluate every machine of the example federation to a complete NixOS system. It needs the `clan` command, which clan-core's flake provides as the `clan-cli` package (this line follows the structure of clan-core's flake; the environment it was written in could not reach git.clan.lol, so it has not been run):

```bash
nix shell "https://git.clan.lol/clan/clan-core/archive/main.tar.gz#clan-cli"
```

In that shell, run:

```bash
tests/eval.sh
```

It copies the example to a temporary directory, points the federation flake's `cclan` input at your checkout (`path:` plus the repository's path) and `pol` at `$POL`, locks the inputs, generates a temporary age key, and runs the real `clan vars generate`: every prompt that needs a person is answered with `cclan-test`, so your real keys never appear. It then runs `cclan gen` and `cclan check`, confirms with `clan vars get` that the keys of every city with services went into clan vars (printing lines like `ok: tokyo on zuzalu-sg1 has DEEPSEEK_API_KEY SONIOX_API_KEY from clan vars`), and finally evaluates every machine to `system.build.toplevel` and prints a JSON document. It passes when all three machines have a `system` field. Nothing is deployed.

`KEEP=1` keeps the temporary federation and the age key, so you can look at what clan vars generated (see section 8 of the walkthrough). `BUILD=1` also builds pol with Nix and starts a city from the store. The first run stops at pol's npm dependencies and prints `pol npm_deps_hash = sha256-...`; run it again as `NPM_DEPS_HASH=sha256-... BUILD=1 tests/eval.sh`. The hash can also be computed beforehand with `nix run nixpkgs#prefetch-npm-deps -- ~/src/pol/package-lock.json`. On an ARM machine without x86_64 emulation, add `EVAL_SYSTEM=aarch64-linux`. When GitHub is slow, pass section 0's override to it: `NIX_FLAGS="--override-input nixpkgs https://channels.nixos.org/nixos-unstable/nixexprs.tar.xz" tests/eval.sh`. Without Nix but with Docker, run `tests/docker-eval.sh`, which does the same.

## 6. Your own federation, and real machines

Create a new federation repository with the cclan you built; `--pol` can point at your local pol checkout. First look at what it would write without `--write`, then add it once you agree:

```bash
./result/bin/cclan init ~/my-federation --domain example.org --pol git+file://$HOME/src/pol
```

```bash
./result/bin/cclan init ~/my-federation --domain example.org --pol git+file://$HOME/src/pol --write
```

The generated `flake.nix` writes the `cclan` input as `github:zuchiangmai/CClan`. The `@cclan/*` clan services come from that input, and the newest code is in `kurtpan666/CClan`, not yet synced there. Until it is, point the input at this repository or at your local checkout when locking:

```bash
cd ~/my-federation && git init -q && git add -A && nix flake lock --override-input cclan github:kurtpan666/CClan
```

For a local checkout, use `--override-input cclan path:$HOME/CClan`. Then `nix develop` enters the federation's shell, which has clan and cclan, and you can work with `cclan city new`, `cclan plan` and `cclan up` as in section 3 onwards of [docs/walkthrough.md](docs/walkthrough.md). You can also open `cclan web` on this repository, or give organizers a version that lives only in the browser with `cclan site`.

Real machines change things, so follow section 10 of the walkthrough step by step. `cclan up <city>` without `--write` only lists the steps it would run in order and the names of the keys clan vars would ask. With `--write`, clan vars asks for the API keys in your own terminal; keys are typed only there and stored in clan vars' encrypted files, and cclan itself never reads, logs or sends a key's value. A machine that already runs NixOS and serves something is not reinstalled with `--install`: first bring its current configuration into the federation, then deploy it with `cclan up`.

## Maintaining this repository: CI and releases

`.github/workflows/` has four workflows. `ci` runs Go's checks and the WebAssembly build on every push and PR. `nix` builds `.#cclan` and `.#site` on every PR and on `main`, with the committed `flake.lock`, on Linux x86_64, Linux aarch64 and macOS, and on Linux also validates the Caddyfile of `nixosModules.site`. Once the repository has the variable `CACHIX_NAME` (the cache's name) and the secret `CACHIX_AUTH_TOKEN` (a token that can push), builds outside PRs are pushed to Cachix as well. `pages` publishes the site when `main` changes. `release` publishes the binaries when a `v<version>` tag is pushed; the tag must equal `version` in `nix/package.nix`, so to release a new version, change it there first, merge, then push the tag:

```bash
git tag v0.3.0 && git push origin v0.3.0
```

`.github/dependabot.yml` updates these actions to versions GitHub supports every month, as PRs.

## When something goes wrong

If `nix build` hangs downloading nixpkgs, GitHub is probably unreachable; use `O` from section 0. If the build fails in `go test`, run `nix log` with the derivation path it prints to see the full test output; `nix develop -c go test ./...` reproduces it locally. If the page's status line says `cclan on 127.0.0.1:8484 · build the WebAssembly with go generate ./internal/cli ...` instead of `in this browser`, this cclan was built without `go generate ./internal/cli`, and the page falls back to running every command on the server; use the cclan Nix builds or a Releases binary, or run `go generate` before building. Pages given to coordinators with `--grant` always run on the server by design: the repository holds contacts, so coordinators get no copy. If `clan machines list` in the terminal says there is no clan on the host, start `cclan web` in a shell that has clan (section 5's `nix shell`, or the federation repository's `nix develop`). If a static site still shows the old version after an update, the service worker kept the old copy; reload once more and the new one takes over. If `git push` is rejected mentioning the `workflow` scope, the token you push with may not change `.github/workflows/`; add it with `gh auth refresh -h github.com -s workflow`, or push over SSH. If `tests/pol-host.sh` cannot find dependencies, run `npm ci` in the pol checkout. If `tests/eval.sh` fails while locking inputs, first make sure `POL` points at a git repository (it is referenced as `git+file://` and only committed content counts), then that git.clan.lol is reachable.
