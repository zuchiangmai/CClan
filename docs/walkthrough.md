# Walkthrough

This is a verification you can follow from start to finish, for spec version 3 (cities on pol V0.3). On a copy of the example federation `examples/zuzalu/`, it walks through every step of a community organizer's journey, from designing a community to a live city. Each step says what to run, what you should see, and what counts as passing. Later sections need more: sections 1 to 6 need only Go or Nix, section 7 also needs a pol checkout and Node 22.18 or later, section 8 needs Docker (or Nix and clan), section 9 explains permissions, and only section 10 touches real servers. The first nine sections change nothing online, and every command in section 10 runs only when you add `--write`. To install the tools first, or to start from the website and the binaries, see [../getstarted.md](../getstarted.md).

The command output here is what really ran on the example on 2026-11-27, and the screenshots of section 2 were retaken on 2026-12-03. The CLI speaks English, and color is off. DIDs, ports and day counts differ with time and machine; everything else should match word for word. Every key is defined in [spec.md](spec.md), every command in [cli.md](cli.md), what `@cclan/pol` does on a machine is in [../nix/services/README.md](../nix/services/README.md), and where the design comes from is in [architecture.md](architecture.md).

## 0. Preparation

Build `cclan` at the root of the cclan repository, then copy the example federation to play with. Every later command runs in the copy, and the repository stays clean. `go generate` first compiles cclan to WebAssembly, so the page in section 2 can run it in the browser; skip it, and the page falls back to running every command on the server. With Nix, `nix build .#cclan` does the same, with the result in `result/bin/cclan`; a cclan installed from Releases carries the WebAssembly too.

```bash
go generate ./internal/cli
go build -o /tmp/cclan ./cmd/cclan
rm -rf /tmp/zuzalu && cp -r examples/zuzalu /tmp/zuzalu && cd /tmp/zuzalu
export CCLAN=$OLDPWD           # where the cclan repository is, for later sections
```

Section 7 needs a pol checkout, by default at `~/src/pol` (point `POL=` elsewhere), with its dependencies installed: `cd ~/src/pol && npm ci`. Section 8 needs Docker running. Its first run downloads clan-core, nixpkgs and pol's npm dependencies, which can take over an hour depending on the network, so you can start it in the background (see section 8) and do the earlier sections meanwhile.

## 1. The example federation

```
$ cclan city ls
Name        Stage     Node      Phase     Window                Domain                 Plan
====        =====     ====      =====     ======                ======                 ====
chiangmai   ready     own node  live      permanent             zuchiangmai.com        village
lanna       ready     node sg1  upcoming  opens in 44 days      lanna.zuzalu.ink       custom
montenegro  archived  node sg1  archived  closed 1282 days ago  montenegro.zuzalu.ink  minimal
tokyo       ready     node sg1  live      permanent             tokyo.zuzalu.ink       gathering

$ cclan node ls
Name       Hosting    Machine         Region  Cities  Names
====       =======    =======         ======  ======  =====
chiangmai  dedicated  chiangmai-node  th      1       chiangmai
sg1        shared     zuzalu-sg1      sg      2/20    lanna tokyo

$ cclan check
ok  zuzalu: 4 cities, 2 nodes, 3 machines, 9 clan instances
warn: cities/lanna.toml:9: (lanna) has no coordinators: the city starts with nobody who can admit residents or change its card; add city.coordinators (a did:zu)
```

The example is a complete federation repository. `cclan.toml` and `cities/*.toml` are the declarations, `cclan/` holds the inventory and files cclan compiled, and `flake.nix` and `clan.nix`, exactly what `cclan init` writes (a test makes sure), tie clan-core, cclan and pol together. Each of the four cities stands for a case. chiangmai is hosted on its own machine, with handles open. tokyo and lanna live on the shared machine sg1, so that machine runs two pol hosts. lanna is a pop-up city that admits anyone (`open`), and deliberately has no coordinator, so `check` gives a warning. montenegro is archived and will not be deployed. No city has its DID recorded yet, so all stages stay at `ready` until section 6 records one and it becomes `live`. This section passes when `check` ends with `ok` and exits with 0; warnings do not change the exit code.

## 2. An organizer designs a community in the browser: `cclan web`

The screenshots in this section were taken running `cclan web` on the example federation, at 1440×900 on the desktop and 390px wide (an iPhone 13) on the phone. When you follow along, the screen should match them; anything that does not is worth reporting.

```
$ cclan web
 cclan  • web

(cclan.toml) /tmp/zuzalu, read only
    open http://127.0.0.1:8484/#t=3f9c...
ctrl-c stops it
```

Open the printed address. What follows `#t=` is a token made for this start only, kept in the address's fragment: browsers never send the fragment in the request URL, and the page carries the token in an `X-CClan-Token` header instead. The left of the page is the "Design a community" form and the right is the same cclan's terminal. The top right says `read only`: this page cannot write anything.

![cclan web just opened: the design form on the left, the terminal on the right, and read only at the top right](img/web/01-start.png)

Look first at the status line above the terminal: `cclan dev in this browser · WebAssembly · ready in 170 ms`. The cclan in this terminal is not on the server. It is cclan itself compiled to WebAssembly, loaded into a Web Worker in the browser, reading a copy of the repository (see "The terminal" below). Type `node ls` at the prompt, and the output should be exactly as in section 1, only in color. Each command is marked on the right with where it ran (`browser` or `host`) and how long it took; reading commands usually take tens of milliseconds. Fuchsia, underlined commands can be clicked to put them on the command line. The two columns scroll on their own, and the page itself never shows a scroll bar; ctrl-\ or Design at the top left hides the form so the terminal takes the whole width.

![node ls in the terminal: each machine's capacity, number of cities and data center](img/web/02-terminal.png)

Now fill in a new city on the left. Name it `Zuzalu Seoul` with the subdomain `seoul`, language `ko`, time zone `Asia/Seoul` and location `Seoul, KR`, choose a plan, then add or remove a few apps. The "Community" part at the top of the form is the community's own introduction. The plan decides which apps come by default, and unchecking or adding one affects only this city.

![The Community part of the form: name, domain, introduction, language and plan](img/web/03-design-community.png)

Scroll down to host services, residents and hosting. With only AI and transcription checked among the host services, the form notes `clan vars will ask for DEEPSEEK_API_KEY, SONIOX_API_KEY`: those two keys will be asked once by clan vars in the operator's terminal, and the web page never touches them. Choose "Coordinators admit" (that is, manual) for joining and check handles; the page reminds you this needs a wildcard DNS record. Enter `did:zu:ewvi7nxzyoun6zhxrhs64oiz` (the example DID from the zu spec) as the coordinator, choose Shared node for hosting and let it pick the nearest data center with room, and leave a contact you are happy for operators to see. The fuchsia command line under the form updates with every change. It is the `cclan city new` this form runs, and copying it into the terminal gives exactly the same result.

![The residents and hosting parts of the form: joining, handles, coordinator DID, hosting and contact](img/web/04-design-residents-hosting.png)

Press Preview, and the terminal on the right runs that command as a preview. It first says which machine the city is placed on (`placed on sg1: fewest cities`), then prints the whole `cities/seoul.toml` it would write, each part with a comment on what it does, ending with `NOTICE: changes not committed`. The "Create city file" button is gray, because the page started read-only.

![After Preview: the terminal prints the cities/seoul.toml it would write, and nothing is written](img/web/05-preview.png)

The page has a few gates worth trying by hand. `city new x --write` in the terminal gives `error: this page is read only; start it with cclan web --allow-write to create cities from it`. `up seoul --write` gives ``error: `cclan up --write` runs on an operator's terminal: it deploys or archives``, even with `--allow-write`; deploys wait until an operator opens them separately with `--allow-deploy` (see the end of this section). `-C / city ls` is refused: the page works only in the repository it was started in.

![Three gates: the read-only page refuses writes, every page refuses deploys, and switching to another repository is refused](img/web/06-read-only-gates.png)

Calling the interface without the token gets 401:

```bash
curl -s -o /dev/null -w '%{http_code}\n' -d '{"line":"city ls"}' http://127.0.0.1:8484/api/run    # 401
```

Once you have checked, press ctrl-c, restart with `cclan web --allow-write`, and open the newly printed address (the token differs every time). The label at the top right becomes `may write city files`. Fill in the same city again and press "Create city file". The terminal prints `(seoul) city written to cities/seoul.toml`, then lists who does what next: the operator runs `cclan city found seoul --write` to record the DID the host makes, and the organizer opens `https://seoul.zuzalu.ink` and signs in as the coordinator.

![Create city file on a writable page: the file is written, with the next steps for operator and organizer](img/web/07-create.png)

Then run `city show seoul` in the terminal to see what the city resolves to: the address, the apps the plan brings, the machine it lands on, the host and relay ports, the data directory, host services and the names of the keys clan vars will ask for, and the coordinator DID. `city did` is still `-`; it comes once the host has started and the operator has run `city found`. The contact is shown here for operators only, and never goes into the registry.

![city show seoul: the city's address, machine, ports, services and key names](img/web/08-city-show.png)

Run `plan seoul` and `up seoul` (without `--write`). `plan` lists what would change in clan's inventory and which generated files are stale. `up` lists the three steps a deploy would run in order (`cclan gen --write`, `clan vars generate`, `clan machines update`), and every key clan vars would ask, which city it belongs to, and under which generator on which machine it is stored. The table has only key names, never values. That is as far as the web page goes: before anyone presses deploy, the operator sees exactly what will happen. The real `cclan up seoul --write` is left to the terminal in section 3.

![The preview of plan seoul and up seoul: inventory changes, three deploy steps, and the keys clan vars will ask](img/web/09-plan-up.png)

Finally run `node show sg1` to see the shared machine with Seoul on it: its capacity (`3 of 20 used`), the cities on it, and each city's domain, host and relay ports, services and joining. On the machine, each city is its own systemd unit `pol-<city>` with its own data directory `/var/lib/pol/<city>`.

![node show sg1: every city on one machine, kept apart](img/web/10-node-show.png)

You can try it on a phone too. At 390px wide the two columns stack, and the page never scrolls sideways. Tables in the terminal keep their column alignment; when too wide they scroll sideways inside the terminal only, rather than wrapping a row over several lines.

<p>
<img src="img/web/11-phone-form.png" alt="The form on a phone" width="300">
<img src="img/web/12-phone-terminal.png" alt="The terminal on a phone, with a table scrolling sideways inside it" width="300">
</p>

Phone keyboards have no Tab, ctrl or arrow keys, so on a touch screen the terminal gets a row of keys underneath: Tab, ^C, ↑, ↓, ←, →, ^R, Esc.

### The terminal: cclan in the browser

The terminal is a small shell (`ccsh`), and the cclan in it is the real cclan. `go generate ./internal/cli` compiles `cmd/cclan` with `GOOS=js GOARCH=wasm` into `cclan.wasm.gz` (about 4 MB), and `cclan web` embeds it. When the page opens, the Worker compiles it once and starts the Go runtime once; after that every command is just a call into this resident program, with no new process. From a cold start to the first command takes under half a second, and each reading command after that takes ten to a few tens of milliseconds. When cclan reads and writes files, Go's system calls land on an in-memory file system in the Worker, holding the repository snapshot the server gives the operator's page (`GET /api/fs`): the city files, `cclan.toml` and `cclan/`, without `.git` and without the encrypted keys in `vars/`. Only the names of the directories `vars/per-machine/<machine>/<generator>` come along, so cclan knows which cities' keys have been asked.

Not every command runs in the browser. The terminal dispatches by the command tree `cclan --json` describes. Commands that write (`--write`), connect to the network (`status`, `dns`, `city found`) or need a machine (`doctor`, `ssh`) go to the server, which runs them with its usual permission checks; after a write the page reloads the snapshot, so the next command in the browser sees what was just written. `clan` and `git` can be typed directly too: the server runs `clan machines list`, `clan vars check <machine>` and `git log --oneline` in the repository, the output streams back to the terminal as it comes, and ctrl-c stops the process on the server. That list is short and only reads. `clan machines update`, which changes machines, goes only through the deploy confirmation below; `clan vars get/set`, which touch keys, are always refused (`clan vars list` is answered in the browser with names only, see below); arguments like `--flake`, `--no-index` and `--output` that read outside the repository or write files are refused too; and only the operator's page can use any of it.

The shell itself works like an ordinary terminal. Tab completes commands, subcommands, flags (with each flag's description), city names, node names, plans, services and file paths, and opens a menu when there are several candidates. Gray text as you type is the most recent command in history starting with what you typed; → or ctrl-f accepts it, and alt-f accepts one word. ↑ and ↓ go only through history starting with the current input, and ctrl-r searches history. ctrl-a, ctrl-e, alt-b, alt-f, ctrl-w, ctrl-u, ctrl-k and ctrl-y mean what they mean in readline; ctrl-l clears the screen, and ctrl-c stops the running command. Commands can be joined with `|`, `;`, `&&` and `||`; `$?` is the last exit code, and the prompt marks a non-zero one. cclan in a pipeline prints no color, just as when its output is not a terminal. The built-ins `ls`, `cd`, `cat` (with color for TOML and JSON), `tree`, `grep`, `head`, `tail`, `wc`, `edit`, `download`, `which` and `jobs` all read the snapshot; `help` lists them all. You can keep typing while a command runs, and commands entered with Enter queue up and run in order; pasting several lines runs them one by one.

![The menu Tab opens: the flags of city new with each flag's description; above it, a pipeline and git log run on the server](img/web/18-completion.png)

![ctrl-r searching history](img/web/19-history-search.png)

The same page also works without a server. `cclan site /tmp/site --write` writes into a directory the page, cclan's WebAssembly, a service worker, and the federation as `seed.json` (without `.git`, `vars/` and every city's `contact`), together with a home page that introduces cclan. Put it on any static host, and opening it gives a federation that lives only in the browser. The home page, `index.html`, describes what cclan does with pictures and a diagram, and fetches cclan in the background while the visitor reads; its cclan button opens the terminal and the form, `cclan.html`, at once, and the terminal's badge leads back home.

![The home page of cclan site: what cclan does, and the cclan button that opens the terminal](img/web/23-home.png)

On the static terminal the top right says `in this browser only`, and cclan runs with `--offline`. `city new --write` and `gen --write` write into the browser's file system, kept in IndexedDB, and survive a reload; `up --write` stops before its first step because it is offline, so nothing is ever half done. After the first visit the service worker keeps the whole site, so later visits need no download and work offline. `Open folder`, or dragging a folder onto the terminal, reads a federation from your computer (again skipping `.git` and `vars/`); `download` packs it as a `.tar` to take away, and `reset` returns to the example.

clan and Nix cannot run in the browser, but what clan reads can be read there. cclan compiles the federation into `cclan/clan.json`, which `clan.nix` hands to clan as it is, so the browser's cclan can answer clan's reading commands the way clan would: `clan machines list` (with `--tags`), `clan show`, `clan vars check <machine>` and `clan vars list <machine>`, as well as Nix's `nix flake metadata` (from `flake.nix` and `flake.lock`). The first, gray line of each answer says where it came from, and the command is marked `browser` on the right. `clan vars check` lists the generators clan vars should have for each city's host services, then looks for each directory under `vars/per-machine/`: missing ones are marked `missing`, with the `cclan up` that will have clan ask for them. Keys are only names; their values are never in the browser. Commands that build, deploy or touch keys (`clan machines update`, `machines install`, `vars generate`, `nix build`) do not pretend to run. They say where they run and list the commands to type in this federation on a computer with Nix; `clan machines update zuzalu-sg1`, for instance, lists `nix develop -c cclan up <city> --write` for every city on that machine. `vars get` and `vars set` are refused outright. On the operator's page, the few commands `cclan web` allows on the host (`clan machines list`, `vars check`, `nix --version`) still go to the real clan and nix on the host, and only the rest are answered in the browser.

![clan on the static page: vars check marks the missing keys, and machines update lists the commands to run on a computer with Nix](img/web/21-clan-in-browser.png)

![clan machines list and nix flake metadata on the static page, both answered from the federation's files without Nix](img/web/22-nix-in-browser.png)

![In the browser only: city new writes into the browser's file system, and up --write stops before its first step because it is offline](img/web/20-browser-only.png)

### Deploying from the page, and coordinators' own pages

The page can also run deploys, but that is a permission operators open separately, off by default. Permissions have two layers. The operator's token is the one printed at start and runs every read-only command; `--allow-write` lets it write city files, and `--allow-deploy` lets it deploy. Coordinators do not get the operator's token. Operators give each city its own token with `--grant`: `--grant tokyo` can only look at and touch tokyo, and `--grant tokyo:deploy` adds the right to deploy tokyo (which counts only when the operator has opened `--allow-deploy`).

```
$ cclan web --allow-write --allow-deploy --grant tokyo:deploy,lanna
 cclan  • web

(cclan.toml) /tmp/zuzalu

operator, may write city files, may deploy:
    open http://127.0.0.1:8484/#t=operator...
coordinators of (tokyo), only this city, may add coordinators, may deploy:
    open http://127.0.0.1:8484/#t=65ef...
coordinators of (lanna), only this city, may add coordinators:
    open http://127.0.0.1:8484/#t=1eab...

every write and deploy from the page is logged below; ctrl-c stops it
```

Give each address to the right person. The page listens only on 127.0.0.1; when a coordinator is not on this computer, bring it to them with ssh forwarding (`ssh -L 8484:127.0.0.1:8484 <operator's computer>`), and do not open `--listen` to the internet.

A deploy always starts from a plan. Run `up tokyo` on the operator's page, and a red frame appears under the plan. It says which steps will run next, as `cclan up tokyo --write --no-input` on the computer running `cclan web`, with the plan's hash. On a page that can deploy, `up` for a city is computed by the server, because the server computes the hash and checks it later. You can also type `up tokyo --write` directly: the terminal first prints the same plan, then asks on the command line `deploy (tokyo), 2 steps on the host? type tokyo to confirm:`, and deploys only if the city's name is typed correctly, with the log flowing into the same block. ctrl-c only stops following; the deploy goes on on the server, and `jobs` brings it back.

![A Deploy button and the plan hash under the plan of up tokyo](img/web/13-deploy-offer.png)

Press "Deploy tokyo" (or type the city's name at the confirmation above), and the server first recomputes the plan and compares it with the hash the button carries: the steps, the keys clan vars will ask, and the contents of `cclan.toml` and every `cities/*.toml`. If any of them changed after the plan was shown, the deploy is refused. Once it matches, the deploy runs in the background and the page keeps pulling its log. clan's output appears line by line, and progress that rewrites one line with `\r` (such as nix's `[3/3] copying paths`) updates in place instead of piling up. At the end the frame turns green (red on failure) and the button becomes "Deployed". A deploy can outlast a request and is not interrupted by closing the page; reopening it shows the same log. While a deploy runs, the page refuses every write, and there is only ever one deploy at a time. The clan in this screenshot is a stand-in that only prints, because there is no real machine here; with the real clan, the log is clan's own output.

![The live log of a deploy: clan vars generate and clan machines update finish step by step, ending with exit 0](img/web/14-deploy-log.png)

If someone changes a city file after the plan was shown, the old button no longer works. In the screenshot, a comment was added to `cities/tokyo.toml` after `up tokyo` was shown; pressing that button again, the server answers that the plan has changed and asks for `up tokyo` to be run again.

![The city file changed after the plan was shown: the deploy is refused](img/web/15-deploy-plan-changed.png)

A coordinator who opens their own address does not see the design form but "Your city": `city show`, `plan`, `up`, `status` and `dns` for their own city only, plus the federation's public `city ls` and `registry`. Looking at another city (`city show lanna`) or a machine (`node ls`) is refused. tokyo's grant carries `:deploy`, so the plan of `up tokyo` has a Deploy button too; lanna's does not, so its plan is visible but has no button, and the server refuses its deploy requests. A coordinator's page gets no snapshot of the repository, because the repository holds every city's contact. So the status line of this page says `cclan on 127.0.0.1:8484`, and every command runs on the server through the same checks; `clan` and `git` are not open to coordinators either.

![tokyo's coordinator page: only tokyo can be touched, and other cities or machines are refused](img/web/16-coordinator-page.png)

Keys never pass through the browser. As long as clan vars still has keys to ask, the plan ends not with a button but with a note: ask the operator to run `cclan up lanna --write` once in their own terminal, so clan vars asks for the keys with hidden input; after that the city can be deployed from the page.

![clan vars still has keys to ask: the page offers no deploy and asks the operator to run it once in a terminal](img/web/17-deploy-blocked.png)

Every write and deploy from the page is logged in the terminal running `cclan web`, with who did it (the operator, or which city's coordinators), which plan, which steps ran and how it ended, as well as refused attempts:

```
2026-11-27 08:05:28 operator: deploy of (tokyo) started, plan ba3cba924db1c7c9, job 4d927b8bfb45: clan vars generate zuzalu-hub zuzalu-sg1; clan machines update zuzalu-hub zuzalu-sg1
2026-11-27 08:05:32 operator: deploy of (tokyo), job 4d927b8bfb45, finished with exit 0
2026-11-27 08:05:34 operator: deploy of (tokyo) refused: the plan changed since it was shown
```

Think before granting `:deploy`. Deploying a city on a shared node means `clan machines update` brings the whole machine to what the repository says now, so changes in the repository to other cities on the same machine go live too, and the portal's machine is updated as well. The plan's table lists those machines. Grant `:deploy` to a city on a shared node only when you trust the coordinator's timing in pressing the button. Once did:zu sign-in is wired up, grants can move from tokens to identities the coordinators sign with; that is the next step.

The screenshots can be retaken with `tests/web-shots.js` and `tests/web-shots-deploy.js`, which say at the top how to start the servers. Run `go generate ./internal/cli` first; otherwise the page has no WebAssembly to load, every command runs on the server, and the status line says so. After retaking them, `tests/home-images.py` remakes the home page's pictures.

## 3. The same with the command line, and what it would make clan do

If section 2 already wrote `seoul` from the page, `rm cities/seoul.toml` before this section, or skip ahead to `plan`. The order JSON zuzalu.ink's wizard sends can become a city file directly, with flags on the command line winning over the order's values:

```
$ cclan city new --from $CCLAN/examples/orders/seoul.json --coordinator did:zu:ewvi7nxzyoun6zhxrhs64oiz --services ai,stt --handles --write
placed on sg1: region sg, fewest cities
(seoul) city written to cities/seoul.toml
(seoul) stage ready, on node sg1

next:
    cclan plan seoul
    cclan up seoul --write
    # => https://seoul.zuzalu.ink
```

`placed on sg1` is automatic placement: a shared city goes on the machine in the same data center with room and the fewest cities. Next, see what it does to clan's inventory, and which commands a deploy would run:

```
$ cclan plan seoul
Change  Kind      Name           Owner    Detail
======  ====      ====           =====    ======
~       instance  cclan-pol      commons  @cclan/pol
~       instance  zuzalu-portal  commons  @cclan/portal

files: cclan/clan.json changed, cclan/registry.json changed, cclan/dns.txt changed

(zuzalu-hub) is updated too: its portal publishes the registry with each city's stage
then `cclan up seoul --write` runs:
    cclan gen --write
    clan vars generate zuzalu-hub zuzalu-sg1
    clan machines update zuzalu-hub zuzalu-sg1

$ cclan up seoul
#  Run                                         Why
=  ===                                         ===
1  cclan gen --write                           cclan/clan.json, cclan/registry.json, cclan/dns.txt out of date
2  clan vars generate zuzalu-hub zuzalu-sg1    create missing secrets
3  clan machines update zuzalu-hub zuzalu-sg1  build and switch

NOTICE: changes not committed, use `--write` to save operation
```

Check three things here. The new city made no new clan instance; the `cclan-pol` instance just gained a city on sg1. The only machines to update are sg1 and hub, which carries the portal; chiangmai's machine is untouched. And `up` without `--write` did nothing. Then look at the whole city:

```
$ cclan city show seoul
ports         host 127.0.0.1:26759  relay 127.0.0.1:36759
data          /var/lib/pol/seoul
admit         manual
services      ai stt
api keys      DEEPSEEK_API_KEY SONIOX_API_KEY  (clan vars prompts)
handles       <name>.seoul.zuzalu.ink
coordinators  did:zu:ewvi7nxzyoun6zhxrhs64oiz
city did      -

next:
  operator: cclan city found seoul --write   # records the DID the host made
  organizer: open https://seoul.zuzalu.ink and sign in with the coordinator identity
```

(The first lines with the order's details are left out above.) Ports are computed from the city's name, so the same name always gets the same pair, and `cclan check` stops any collision on one machine.

## 4. One machine, many cities: each city's layer

```
$ cclan gen --write
$ cclan node show sg1
City   Domain            Port   Relay  Services              Admit   DID
====   ======            ====   =====  ========              =====   ===
lanna  lanna.zuzalu.ink  24921  34921  ai stt link geo sola  open    -
seoul  seoul.zuzalu.ink  26759  36759  ai stt                manual  -
tokyo  tokyo.zuzalu.ink  25993  35993  ai stt link geo sola  manual  -

systemd units pol-<city> and pol-<city>-relay; data in /var/lib/pol/<city>; `cclan node show sg1 --json` prints every layer
```

sg1 now has three cities, each becoming two systemd units and a data directory of its own. `cclan node show sg1 --json` prints the layer each city's host reads at start. seoul's looks like this (one patch per line):

```
{"op": "config", "id": "http",    "config": {"hostname": "127.0.0.1", "origins": ["https://seoul.zuzalu.ink"], "port": 26759}}
{"op": "config", "id": "did",     "config": {"data": "/var/lib/pol/seoul", "dev": false, "directory": "https://plc.zuzalu.ink"}}
{"op": "config", "id": "records", "config": {"data": "/var/lib/pol/seoul"}}
{"op": "config", "id": "auth",    "config": {"loginPage": "https://seoul.zuzalu.ink/login"}}
{"op": "config", "id": "cities",  "config": {"admit": "manual", "appoint": ["did:zu:ewvi7nxzyoun6zhxrhs64oiz"], "create": true,
                                             "endpoint": "https://seoul.zuzalu.ink", "handle": "seoul.zuzalu.ink",
                                             "keyFile": "/var/lib/pol/seoul/city.json", "name": "Zuzalu Seoul"}}
{"op": "disabled", "id": "near", "disabled": false}
{"op": "disabled", "id": "ai",   "disabled": false}
{"op": "disabled", "id": "stt",  "disabled": false}
{"op": "config", "id": "garden",  "config": {"domain": "seoul.zuzalu.ink"}}
```

This is pol's own layer format, the same kind of thing as `deploy/zuchiangmai.com/layer.json` in the pol repository. Check that `create` is true, because the city's DID is not recorded yet; that `appoint` holds the coordinator; that only the two services seoul chose are on; and that `garden.domain` is set only because handles are open. Section 7 hands this layer as it is to a real pol host.

## 5. The coordinator's DID, and more coordinators

```bash
cclan city coordinator seoul did:zu:<another coordinator> --write      # add one
cclan city coordinator seoul did:zu:<another coordinator> --remove --write
cclan city show seoul | grep coordinators
```

A coordinator's DID must be a valid `did:zu:` followed by 24 base32 characters (`did:plc:` is accepted too); `cclan` refuses a wrong one on the spot. The list is used once, when the city is founded: the host appoints them as coordinators. Later appointments follow the city's own governance inside the city, and changing this list does not remove anyone already appointed.

## 6. Recording the city's DID

The city's DID is made by the host on first start, and the operator records it after the deploy. The real flow is `cclan city found seoul --write`: it asks `https://seoul.zuzalu.ink/.well-known/pol-city` and writes the DID it answers into `city.did`. There is no live city locally, so give one directly with `--did` (the one section 7's local host made works):

```
$ cclan city found seoul --did did:zu:l7tfn2jdwe4r4p7zi54zvhma --write
city DID from --did
(seoul) city DID did:zu:l7tfn2jdwe4r4p7zi54zvhma recorded

next:
    cclan up seoul --write

$ cclan city show seoul | grep -E 'stage|city did'
stage         live
city did      did:zu:l7tfn2jdwe4r4p7zi54zvhma
```

Once recorded, seoul's `create` in `cclan node show sg1 --json` becomes false: from then on the host reports an error when its key file is missing, instead of quietly founding a second city, which guards against a botched restore. seoul's `stage` in `cclan registry` becomes `live` too; this is the value zuzalu.ink's progress page reads.

## 7. Starting the city with a real pol host (needs a pol checkout)

`tests/pol-host.sh` hands the layer cclan compiled for a city to the real host in a pol checkout, starting it the way `pol-<city>.service` does on a machine. It changes only two things: the data directory and ports move to a temporary directory, and the did:zu directory becomes pol's own development directory `@pol/devdir/server`, listening only on 127.0.0.1, so nothing is registered with https://plc.zuzalu.ink. At the root of the cclan repository:

```
$ tests/pol-host.sh tokyo
(tokyo) layer of zuzalu-sg1, keys DEEPSEEK_API_KEY SONIOX_API_KEY
[devdir] did:zu directory for development on http://127.0.0.1:41235
[http] listening on http://127.0.0.1:41234
[cities] made the city did:zu:j3rd66ky3h4dhym5rxjy6zhn; its keys are in /tmp/tmp.dXhhQpGiby/data/city.json
[cities] operating did:zu:j3rd66ky3h4dhym5rxjy6zhn (admission: manual)
[stt] no key in SONIOX_API_KEY: only coordinators see the service, to read its state
[ai] no key in DEEPSEEK_API_KEY: only coordinators see the service, to read its state
[cities] the city is called Zuzalu Tokyo
ok: /.well-known/pol-city {"did":"did:zu:j3rd66ky3h4dhym5rxjy6zhn","name":"Zuzalu Tokyo","listed":true}
ok: /.well-known/zu-svc 200 application/cbor
```

It passes with the last two `ok` lines: the host made the city's DID itself (its key is in the city's data directory and never passes through the repository), used the joining rule and the name from the layer, and answered correctly on both well-known endpoints. The two lines in the middle say that without API keys the services still start, visible only to coordinators; this is exactly what happens on a machine when a clan vars prompt is left empty. Run it again with a key and those two lines are gone: `DEEPSEEK_API_KEY=sk-... tests/pol-host.sh tokyo`. Try open joining with another city: `tests/pol-host.sh lanna` should print `admission: open`. It can also start the city section 3 created in the copy: `PORT=41300 tests/pol-host.sh seoul /tmp/zuzalu`. With `HOLD=1` the host keeps running until you press ctrl-c, and meanwhile you can `curl http://127.0.0.1:41234/.well-known/pol-city` yourself.

## 8. Real clan-core evaluation, clan vars, and building pol with Nix (needs Docker, or Nix and clan)

This section answers two questions that cannot be checked in the cloud: whether the real clan-core can evaluate every machine of the example federation to a complete NixOS system, and whether pol builds with Nix and starts a city from the Nix store. It installs Nix in Docker and runs `tests/eval.sh`, using only what is committed in the pol checkout (`origin/main` by default) and never the working tree:

```bash
tests/docker-eval.sh                      # evaluate, generate vars, build pol, start a city
POL_REV=HEAD tests/docker-eval.sh         # use the branch the pol checkout is on
BUILD= tests/docker-eval.sh               # evaluate only, no build
```

It does these things in order, stopping with the reason at any failure. First it copies the example to a temporary directory, locks the flake inputs (with pol pointing at your checkout), generates a temporary age key, and runs the real `clan vars generate`: every prompt that needs a person, including every city's API keys, is answered automatically with `cclan-test`. Second it runs `cclan gen` and `cclan check`, then checks each city with services: it reads the contents of `pol-<city>-keys/env` on the machine with `clan vars get` and confirms every key that should be asked is in it. This step should print lines like:

```
ok: chiangmai on chiangmai-node has DEEPSEEK_API_KEY SONIOX_API_KEY from clan vars
ok: lanna on zuzalu-sg1 has DEEPSEEK_API_KEY SONIOX_API_KEY from clan vars
ok: tokyo on zuzalu-sg1 has DEEPSEEK_API_KEY SONIOX_API_KEY from clan vars
```

Third it evaluates every machine to `system.build.toplevel` with `nix eval` and prints a JSON document: each machine's system derivation, root's SSH authorized keys, the pol units on machines with cities (`pol-lanna`, `pol-lanna-relay`, `pol-tokyo`...), the vars generators (`pol-lanna-keys`...) and the names of Caddy's sites. It passes when all three machines have `system`. sg1's `caddy` should have `lanna.zuzalu.ink` and `tokyo.zuzalu.ink`; chiangmai-node's should have `zuchiangmai.com, chiangmai.zuzalu.ink` (the domain and alias share a site), `*.zuchiangmai.com` for handles, and the local-only ask endpoint `http://127.0.0.1:19999`. Fourth (`BUILD=1`, on by default in Docker), it computes the npm dependency hash from pol's `package-lock.json` and prints `pol npm_deps_hash = sha256-...`, uses it to build pol (the workshop apps and pages), the iroh relay and every pol unit on the first machine with cities, then starts that machine's first city from the Nix store (by name, chiangmai on chiangmai-node) and waits for it to answer on `/.well-known/pol-city`:

```
ok: built pol and pol-chiangmai-relay.service pol-chiangmai.service on chiangmai-node
ok: /.well-known/pol-city {"did":"did:zu:...","name":"Zuzalu ChiangMai","listed":true}
ok: /.well-known/zu-svc 200 application/cbor
ok: chiangmai runs from the store
```

This last step goes through the same `tests/pol-host.sh` as section 7, only with the pol built in the Nix store; the directory is again the local-only development directory, and nothing is registered with https://plc.zuzalu.ink.

The first run can take over an hour; after that the Nix store stays in the Docker volume `cclan-nix` and a run takes minutes, and `docker volume rm cclan-nix` deletes it. The container goes online through Docker Desktop's built-in proxy by default (`PROXY=` turns it off); when npm is slow, add `NPM_MIRROR=https://mirrors.cloud.tencent.com/npm`, which changes neither the results nor the hash. On a machine that already has Nix and clan, run `tests/eval.sh` directly instead of Docker (see section 5 of [../getstarted.md](../getstarted.md)). To see what clan vars generated with your own eyes, run `KEEP=1 tests/eval.sh`, which prints where it kept the temporary federation and the age key at the end, then:

```bash
export AGE_KEY=$(cat <the kept directory>/.age-key)
clan vars list zuzalu-sg1 --flake <the kept directory>
clan vars get zuzalu-sg1 pol-tokyo-keys/env --flake <the kept directory>   # DEEPSEEK_API_KEY=cclan-test ...
```

The encrypted secret files are under `vars/per-machine/zuzalu-sg1/pol-tokyo-keys/env/` in the kept directory, and without the age key their contents cannot be read.

## 9. Three layers of permission

Permissions have three layers. The first two show in the evaluation output of section 8; the third shows in a live city. The first is operators: `[[operators]]` in `cclan.toml`. Their SSH keys are in root's authorized keys on every machine, and they are the age recipients of every clan vars secret (`tests/eval.sh` swaps the recipients for a temporary key so it can run unattended, so check this in your own federation in `vars.settings.recipients` of `cclan/clan.json`). Only they can run `cclan up --write` and log in to machines. The second is a city's stewards: a dedicated city can write `[[stewards]]` in its own file (the example's chiangmai has one, bob). A steward's key appears only on that city's own machines, and they are recipients only of those machines' secrets. In the JSON of section 8, `root` of `chiangmai-node` should have bob in addition to what `zuzalu-sg1` has, and sg1 has no stewards at all, because shared machines belong only to operators. Cities on one machine are kept apart too: each city's host runs as its own system user `pol-<city>`, its data directory has mode 0700, and its API key environment file is readable only by the city's user.

The third layer is the people in the city. It is not on the machine but in the city's records, decided by the pol host under the Zu protocol's city governance rules. A coordinator opens `https://<city>/`, signs in with their own did:zu (the login page is `auth.loginPage` from the layer) and applies to join. When the host sees a coordinator from the list apply, it admits them and then appoints them coordinator, and the host's log shows `the city made did:zu:... coordinator` (on the machine, with `journalctl -u pol-<city>`). Then apply to join with an identity not on the list. A city with `admit = "manual"` (tokyo, seoul) leaves the application waiting until a coordinator admits it in the city; a city with `admit = "open"` (lanna) admits it at once. Operators have no privilege at all in this layer: root on the machine can stop the host, but cannot sign for anyone.

## 10. Real machines (optional, changes things)

Only after all of the above passes is it the real servers' turn. Every command in this section changes machines, so run them only in a federation repository you have prepared, never on the example. First create your own federation with `cclan init` (see [../README.md](../README.md)), and write the machines' addresses, the operators' keys and `[pol] npm_deps_hash` in `cclan.toml` (`nix run nixpkgs#prefetch-npm-deps -- ~/src/pol/package-lock.json` computes it). Then:

```bash
cclan up commons --install --write    # wipes and reinstalls the machines in cclan.toml
cclan city new tokyo --name "Zuzalu Tokyo" --coordinator did:zu:<coordinator> --services ai,stt --write
cclan dns tokyo                       # add the listed records to DNS before going on
cclan up tokyo --write                # clan vars asks once for each API key, hidden; empty keeps it off for now
cclan city found tokyo --write        # records the city DID the host made
cclan up tokyo --write                # makes create false and the registry live
cclan status tokyo                    # DID matches, services answer, certificate days
```

`--install` is for new machines only: it repartitions the disk. A machine already running NixOS, especially one serving something already, is not installed but deployed with `cclan up` once its current configuration is part of the federation; otherwise the deploy replaces what runs there. The coordinator then opens the city, signs in and applies to join as in section 9, and becomes coordinator. To see it on the machine with your own eyes, `cclan ssh tokyo` opens a shell on sg1, `systemctl status pol-tokyo pol-tokyo-relay` shows the two units, `cat /etc/cclan/pol.json` shows which cities the machine has, and `ls -ld /var/lib/pol/*` shows each city's data directory belonging to its own user.

## 11. How far each layer is verified

The table shows how far each layer has been verified (updated 2026-12-03). Once you have run section 8, its row can say "passes" too.

| Layer | How it was verified | Result |
| --- | --- | --- |
| CLI, spec and compiler | `go test ./...`, `gofmt`, `go vet`, the example's `cclan check`, run by CI on every PR | Passes |
| `cclan web` | Unit tests (the allow-list, tokens, `-C`, the scope of coordinator grants, deploy plan comparison and background jobs, no deploy while clan vars still has keys to ask, the allow-list of clan and git on the host); Playwright through the form, preview, writing a city file, phone width, deploying from the page with a stand-in clan, and the terminal's dispatch between host and browser | Passes |
| cclan in the browser | The WebAssembly build is checked in CI; Playwright runs the operator page and the static site in Chromium, including the home page, the cclan button and an offline reload after the service worker takes over; the browser's clan and nix reading commands have unit tests | Passes |
| Nix builds and releases | The `nix` workflow builds `.#cclan` and `.#site` with the committed `flake.lock` on Linux x86_64, aarch64 and macOS; the `pages` workflow publishes the site to GitHub Pages; the build steps of `release` and `install.sh` (including download through `gh` and refusal on a checksum mismatch) were simulated locally | Passes; the first real release waits for a tag |
| Serving the site from a NixOS machine | `checks.<linux>.site-caddy` validates the Caddyfile `nixosModules.site` writes; real Caddy served it locally and Chromium loaded it, ran commands in the browser and reloaded offline without console errors | Passes; not yet deployed to a real domain |
| The `@cclan/pol` module | `tests/pol-module.nix` evaluates two example machines with stubs for clan's options; the generated Caddy configuration passes `caddy validate`; the ask endpoint answers 200 only for one-level names under a city's domain | Passes |
| Layers handed to a real pol host | `tests/pol-host.sh` of section 7, against a checkout of pol's `main` and against pol built by Nix | Passes: founding, joining rules, both well-known endpoints |
| Building pol with Nix | `nix/pol/package.nix` really built against a checkout of pol's `main` (this fixed pages being written to the wrong directory) | Passes |
| Real clan-core evaluation and clan vars | `tests/docker-eval.sh` of section 8 | Waiting for you to run it locally |
| Appointing coordinators and joining | Sections 9 and 10, needing a live city and a browser | Waiting for real machines |

No `clan machines install` has run on a real server yet, and Caddy's on-demand certificates are verified only as far as the configuration and the ask endpoint, without a real request to Let's Encrypt. The interface through which zuzalu.ink reads orders is not in this repository; an order JSON file stands in for it for now, and once it is connected its output only needs to go to `cclan city new --from -`.
