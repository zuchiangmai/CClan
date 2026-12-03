# CLI reference

`cclan` speaks English everywhere: commands, help, tables, errors and hints. Its look is taken from [pico.sh](https://pico.sh/). Run without arguments, it prints a prompt line and then a man page, like pico's home page: DESCRIPTION, usage as a command followed by a `# =>` result, a COMMANDS table, and SEE ALSO in brackets. Messages are lowercase with the subject in parentheses, such as `(tokyo) city written to cities/tokyo.toml`. Every command that changes something shows by default only what it would do, ending with `NOTICE: changes not committed, use --write to save operation`, and runs only with `--write`. The colors follow pico's TUI: a black label on purple, green for healthy and live, red for failure, orange for warnings, fuchsia for commands you can copy, and gray for secondary information. Output that is not a terminal is not colored, and `NO_COLOR` turns color off. Every command takes `-h` and `--json`. The contract for scripts and agents is in "For scripts and agents" below; where data lives and who can read it is in [privacy.md](privacy.md).

## Global flags

| Flag | Description |
| --- | --- |
| `-C dir` | Run in dir, looking upwards for `cclan.toml` |
| `--json` | stdout holds exactly one JSON document; human output, notices and errors (one JSON object per line) go to stderr |
| `--offline` | Refuse every network request and every clan or ssh command (also `CCLAN_OFFLINE=1`) |
| `--no-input` | Never wait for a person: a step that would ask a person for input is not run, and the command exits with 3 (also `CCLAN_NO_INPUT=1`) |
| `--no-color` | No color |
| `--write` | Carry out operations that change things; an error on read-only commands |
| `--now date` | Assume today is that date, to preview the phase of a pop-up city on a given day |

## Cities

`cclan city new <subdomain>` declares a city. Common flags: `--name` (the community's name), `--about`, `--lang`, `--plan gathering|village|minimal`, `--apps +sola,-tape` (add to or remove from the plan, or give the full list), `--services ai,stt` (the host services the city turns on; by default those its apps use, `none` for none), `--admit manual|open` (coordinators admit one by one, or anyone can join), `--handles` (residents get `<name>.<domain>`), `--coordinator did:zu:...` (comma-separated, several allowed), `--contact`, `--popup --opens --closes`, `--timezone` and `--location`. A shared city is placed by `--region` on the machine with room and the fewest cities, or on the one `--node` names. `--dedicated --host <ip> [--disk]` declares a machine of its own, with your SSH key as its first steward. `--from <file>` or `--from -` reads the order JSON zuzalu.ink sends; flags on the command line win, and an old `founder` field in the order is taken as a coordinator with a warning. Before writing, the whole federation is validated with the new file.

`cclan city ls` lists every city's stage, machine, phase, window, domain and plan. `cclan city show <city>` shows the order, the machine, both ports, the data directory, how residents join, the host services and the API keys they need, whether handles are open, the coordinators, the city's DID, and who should do what next; `--json` gives its entry in the registry (without contacts).

`cclan city coordinator <city> <did>` adds a coordinator to a city, and `--remove` removes one. The host appoints these coordinators when it founds the city (pol's `cities.appoint`); later appointments happen inside the city. `cclan city found <city>` records the city's DID once the host has made it: it asks the city's domain for `/.well-known/pol-city` and writes the DID it answers into `city.did`; `--did` gives it directly. Once it is recorded, the next `cclan up` starts a host that no longer founds a city when its key file is missing, so a botched restore is an error instead of a quiet second city.

## Machines

`cclan node ls` lists shared and dedicated machines with their clan machine names, data centers, number of cities and room left. `cclan node show <machine>` lists every city on the machine: domains, http and relay ports, data directory, the services turned on and the keys to ask for; `--json` gives the layer each city's host starts with, exactly as in `cclan/clan.json`.

## Compiling and deploying

`cclan check` validates every declaration and that `cclan/` is up to date. Problems are listed as a table of "where, problem" and the command exits with 1. Warnings (which do not change the exit code) include pop-up cities entering sunset and cities without coordinators. It suits the CI of every PR. `cclan gen` regenerates the three files under `cclan/`. `cclan plan [city...]` shows what the declarations would change in clan's inventory compared with `cclan/clan.json` on disk (or `--against <git revision>`), and which machines would need a new deploy; selecting a shared city includes the machine it lives on. `--diff` also prints a line diff.

`cclan up [city...]` runs, in order: regenerate; with `--install`, detect hardware, write the disk layout and install machines that are not installed yet; `clan vars generate` (on the first deploy of a city with services, it asks once for each API key with hidden input; leaving one empty keeps that service off for now; the keys are stored encrypted in the repository); `clan machines update`. Selecting a city deploys the machine it lives on, and the portal's machine (the registry carries every city's stage, which zuzalu.ink's progress page reads). `commons` stands for the commons' machines. Archived cities and cities without a machine are skipped. A pop-up city that has closed needs `--force`, as does a local branch behind its upstream. At the end it lists every city's address, adding the `cclan city found` step for cities whose DID is not recorded yet.

## The web page

`cclan web` starts a page on 127.0.0.1:8484 (`--listen` changes it) and prints its address with a token. The right of the page is cclan's terminal, running the same commands with the same output, and commands can be clicked to run again. The left is the "Design a community" form, which writes the `cclan city new` command it stands for as you type and runs it as a preview. By default only read-only commands run (`check`, `plan`, `city ls/show`, `node ls/show`, `registry`, `dns`, `status`, and `up` and `sunset` without `--write`). With `--allow-write`, `city new`, `city coordinator`, `city found` and `gen` can write to the repository. Every request needs the token (`--token` sets the operator's; random by default), `-C` is refused, and commands queue one at a time with a 60-second timeout. `--grant tokyo,seoul:deploy` issues a token for each city's coordinators that runs only commands naming their own city (and the public `city ls` and `registry`). With `--allow-deploy`, the operator and grants with `:deploy` can deploy a city from the page: run `up <city>` to see the plan, then press Deploy under it. The server recomputes the plan and compares hashes, and only if they match runs `cclan up <city> --write --no-input` in the background, with the log shown live on the page. Keys never pass through the page: while clan vars still has keys to ask, the page offers no deploy and asks the operator to run it once in a terminal. Every write and deploy is logged in the terminal running `cclan web`.

After `go generate ./internal/cli` (the Nix package does it for you), `cclan web` carries cclan's own WebAssembly build (`GOOS=js GOARCH=wasm`, about 4 MB gzipped). The operator's page loads it into a Web Worker, fetches a snapshot of the repository from `GET /api/fs` (without `.git`, the contents of `vars/`, or files over 512 KB) and puts it in the Worker's in-memory file system. Reading commands then run in the browser, usually in tens of milliseconds. Commands that write, connect to the network or need the machine are handed to the server's `/api/run` according to `write`, `network` and `input` in `cclan --json`, and the snapshot reloads after a write. `clan`, `git` and `nix --version` run on the server through `POST /api/exec` and stream back as JSON lines. Only reading subcommands are accepted (`clan --version`, `machines list`, `show`, `vars check`, `backups list`; `git log`, `status`, `diff`, `show` and the like); arguments that change machines, touch keys or reach outside the repository are refused, and only the operator can use it. On a page that can deploy, `up <city> --write` first shows the plan the server computed, then asks for the city's name to be typed on the command line. A coordinator's page gets no snapshot, and its commands run on the server. Without the WebAssembly build, the page hands every command to the server as before.

The same files on any static site are a cclan that lives only in the browser and runs with `--offline`, keeping its data in that browser's IndexedDB. With no host to ask (a static page, or a subcommand the host does not run), the terminal's `clan` and `nix` are answered by the browser's cclan: `clan show`, `machines list [--tags]`, `vars check` and `vars list` read `cclan/clan.json` and the directory names under `vars/`, and `nix flake metadata` reads `flake.nix` and `flake.lock`. Subcommands that need Nix, keys or a machine say where they run, list the commands to type, and exit with 1. The terminal's keys and built-in commands are listed by `help`.

`cclan site <dir>` writes this page as a static site: a home page, `index.html`, that introduces cclan with pictures (`home/*.webp`), and behind its cclan button the terminal and form, `cclan.html`; both carry a CSP meta. With them come the Worker, `wasm_exec.js` and `cclan.wasm.gz` under `app/`, `seed.json`, and an `sw.js`. On a visitor's first visit the browser downloads these files (about 4 MB); the home page registers the service worker, so cclan downloads while the visitor reads, and the terminal opens at once. The service worker keeps the files in the browser, so later visits start at once and work offline. The name in `sw.js` carries a hash of every file, so the visit after a site update switches to the new version. `seed.json` is the federation `-C` points at: like the operator page's snapshot it has no `.git` and no `vars/`, and every city's `contact` is removed; `--empty` leaves the federation out. A directory that already holds `cclan.toml` is refused, and a site written inside the federation does not go into its own `seed.json`. When cclan carries no WebAssembly (`go generate ./internal/cli` never ran), the command says so and stops. `nix build .#site` makes the same site from the example federation, and `nixosModules.site` serves it with Caddy from a NixOS machine (see [../getstarted.md](../getstarted.md)).

## Operations

`cclan status [city...]` asks every domain of every city for `/.well-known/pol-city` and `/.well-known/zu-svc`, the portal for the registry and every app for its health path. It reports whether the DID the host answers equals `city.did`, whether the services answer, and how many days the certificates have left; it exits with 1 on any fail or mismatch. `cclan dns [city...]` lists the records every public name needs (cities with handles also need `*.<domain>`) and checks them live; `--zone` prints a zone file instead. `cclan registry` prints the registry the portal publishes.

`cclan sunset <city>` closes a pop-up city once its window has ended: it counts residents, backs up its data directory one last time, marks it archived, regenerates, and says what to deploy. `cclan doctor` checks the toolchain, your identity, the repository's integrity, and whether pol's locked version is on `origin/main`. `cclan ssh <city>[/<machine>]` opens a shell through clan: a shared city opens the machine it lives on, and `commons/hub` opens a commons machine. `cclan version` prints the version.

## For scripts and agents

cclan's users are communities, but the one typing is often an operator's script or an agent working for an organizer. So what each command promises a machine matters as much as what it promises a person, and it is written down as rules you can check.

First, commands describe themselves. `cclan --json` prints the whole command tree: each command's arguments, flags (name, type, description, default), whether it takes `--write`, where on the network it connects (`network`) and whether it waits for input (`input`), plus the global flags, environment variables, the meaning of exit codes, and the data map (where each kind of data lives and who can read it). `cclan <command> -h --json` prints just that command. Agents should learn cclan from this description, not by parsing help text.

Second, with `--json`, stdout is always exactly one JSON document. Commands that already have JSON output (`check`, `plan`, `gen`, `city ls`, `city show`, `node ls`, `node show`, `registry`, `dns`, `status`, `doctor`, `version`) keep it. Every other command, including the writing `city new`, `city coordinator`, `city found`, `up`, `sunset` and `init`, ends with an envelope `{"command", "ok", "exit", "write", "error"?, ...}` plus the fields the command records: `city new` gives `file`, `node`, `url` and the `content` it would write; `up` gives `steps` (each step's command and reason), `notes`, `endpoints`, and the `prompts` clan vars would ask (each with only the machine, city, generator and key name, never a value); `city found` gives `did` and where it came from. Usage errors are an envelope too. Human output goes to stderr, where notices and errors are one `{"level":"warn"|"error","message":...}` per line, and clan's own output is sent to stderr as well, so `cclan --json up tokyo | jq .steps` always works.

Third, without `--write` nothing ever changes, and a command's preview and its run give the same plan, so an agent can preview, show it to a person, and then run it with `--write`. Fourth, exit codes are stable (table below), and 3 means exactly "this step needs a person". With `--no-input` (or `CCLAN_NO_INPUT=1`), `cclan up --write` exits with 3 before running any step if clan vars would ask for a new city's API keys, and says to run it once in a terminal; `ssh` and `web` exit with 3 too. Fifth, `--offline` (or `CCLAN_OFFLINE=1`) keeps cclan off the network: HTTP requests and DNS queries are refused, clan and ssh are not run, and only local git reads happen. The deploying `up --write` and `sunset --write` refuse before their first step instead of doing half. Purely local work (validation, plans, generation, `city new`, `city found --did`) works offline as usual, which suits agents in a sandbox or CI.

A typical agent flow: `cclan --json` to read the command tree; `cclan --json city new seoul --from order.json` to preview, showing `content` to a person; `--write` once they agree; `cclan --json check` to confirm `ok`; `cclan --json --no-input up seoul --write` to deploy. If the exit code is 3, tell the operator the key names listed in `prompts` and ask them to run it once in their own terminal. The keys never pass through the agent.

## A complete example

```bash
cclan init zuzalu --domain zuzalu.ink --pol git+file://$HOME/src/pol --write
```

```bash
cd zuzalu && git init && git add -A
```

Declare the commons' machines, the portal, backups and a shared machine `[nodes.sg1]` in `cclan.toml`, then:

```bash
cclan up commons --install --write
```

```bash
cclan web --allow-write    # organizers design a community on the page and write cities/tokyo.toml
cclan web --allow-deploy --grant tokyo:deploy    # the operator and tokyo's coordinators can deploy tokyo from the page
```

```bash
cclan plan tokyo && cclan up tokyo --write
```

On first start the host makes the city's DID and appoints the coordinators; a coordinator opens `https://tokyo.zuzalu.ink` and signs in with their own did:zu. Then:

```bash
cclan city found tokyo --write && cclan up tokyo --write
```

```bash
cclan status tokyo
```

## Exit codes

| Code | Meaning |
| --- | --- |
| 0 | Success; a command without `--write` showed its plan and changed nothing |
| 1 | The command ran but found a problem: invalid declarations, stale output, a failed check, DNS that does not match, an external command that failed, or a refusal while offline |
| 2 | Usage error: an unknown command, a wrong flag, `--write` on a read-only command; nothing ran |
| 3 | A person is needed: under `--no-input`, a step would ask a person for input (an API key prompt, an interactive shell, a browser); nothing ran |

## Environment variables

| Variable | Description |
| --- | --- |
| `CCLAN_CLAN` | Path to the clan executable; `clan` on PATH by default |
| `CCLAN_POL` | Path to a pol checkout; wins over `pol.checkout` |
| `CCLAN_OFFLINE` | Same as `--offline` |
| `CCLAN_NO_INPUT` | Same as `--no-input` |
| `NO_COLOR`, `CLICOLOR_FORCE` | Turn color off or force it |
| `AGE_KEY`, `AGE_KEYFILE` | clan's age identity; when neither is set and no identity file is in the usual places, cclan passes `~/.ssh/id_ed25519` to clan as `AGE_KEYFILE` |
