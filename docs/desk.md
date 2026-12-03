# The order desk: a proposal

> **Status: proposal, nothing here is built.** It describes the one piece of the backend that does not exist yet, how an order travels from an organizer's browser to the operators, and names the decisions that are still open. Sections 1 and 2 are facts about today; the rest is a design to argue with.

## 1. What exists

The path from a city file to a running city is complete and needs no server of cclan's own: `cities/<name>.toml` in the federation repository, `cclan plan`, `cclan up` through clan, `cclan city found`. The public side is also in place, as declarations:

| Piece | Where | State |
| --- | --- | --- |
| The page: a form that writes `cclan city new`, and cclan itself as WebAssembly | `cclan site`, `nixosModules.site` | Live on zuzalu.ink |
| An order as data | `order` in `internal/cli/cmd_city.go`, `examples/orders/seoul.json` | `cclan city new --from order.json` turns it into a city file |
| The public registry: `reserved`, `taken`, and per city `stage` and `order` | `cclan/registry.json`, published by `@cclan/portal` at `/.well-known/cclan/registry.json` | Compiled; not published for zuzalu.ink yet |
| A place for a backend | `api` in `[commons.blocks.portal]`: `/api/*` goes to it | Declared; nothing answers there |
| The operator's own page | `cclan web`: `/api/info`, `/api/fs`, `/api/exec`, `/api/run`, `/api/deploy`, on 127.0.0.1 with tokens | Works, and is not a public service |

## 2. What is missing

On zuzalu.ink an organizer can design a city and preview it, and the city file stays in that browser. The only way to an operator is Download, a `.tar` to send by some other channel. The site that used to take orders (`/api/orders`, `/api/check`, the progress page `/o/<id>`) is no longer deployed, so three things have no home:

1. **Sending an order** to the operators from the page.
2. **Asking whether a name is free** against the real federation, not the example in `seed.json`.
3. **Following an order** from submitted to live.

Two of the three need no new server. The registry already answers 2 (`reserved`, `taken`) and most of 3 (`stage`), and it is a static file that changes only when the repository does. Only receiving an order needs something that listens.

## 3. The proposal: `cclan desk`

A small service inside the cclan binary, on the portal's machine behind Caddy at `/api/*`. It does one thing: it takes orders into an inbox. Operators empty the inbox from their own computers with cclan.

```
  organizer's browser                portal machine                    operator's computer
  ───────────────────                ──────────────                    ───────────────────
  form ── POST /api/orders ───────▶  cclan desk ── inbox/<id>.json
       ◀─ {id} ──────────────────                        ▲
                                                         └── ssh ───── cclan order ls / show
  GET /.well-known/cclan/registry.json  (static)                       cclan order accept <id> --write
       reserved, taken, stage, order                                     = cclan city new --from
                                          ◀── cclan up ──────────────  git commit, cclan up --write
```

### What the desk answers

| Request | Answer | From |
| --- | --- | --- |
| `POST /api/orders` | `{id}`, or the same error `cclan city new` would print | Validates with the code of `city new --from`, against the registry and the catalog compiled into the binary; writes `inbox/<id>.json` |
| `GET /api/orders/<id>` | `submitted`, `declined`, or the city's `stage` | The inbox; once the registry has a city with this `order`, the registry |
| `GET /api/check?sub=` | free, reserved, taken, or waiting in the inbox | The registry and the inbox |

An order's id is random, long enough not to be guessed, and is the only thing needed to follow it; the organizer keeps the link. The progress answer carries the city's name, domain and stage and nothing else.

### What operators run

- `cclan order ls` and `cclan order show <id>` read the inbox over ssh, the way `cclan ssh` reaches a machine. No new credential: whoever can deploy can read orders.
- `cclan order accept <id> [--node sg1] --write` is `cclan city new --from` on that order, and records the order's id in the city file. From there it is an ordinary change to the repository: `cclan check`, `cclan plan`, a commit, `cclan up`.
- `cclan order decline <id> --reason "..." --write` marks it in the inbox, so the organizer's link says so.

An accepted order leaves the inbox once the published registry carries its city. Nobody edits a state by hand: `submitted` means "in the inbox", and every later state is the `stage` the compiler already computes from the repository.

### What the page gains

- On a site with a desk, **Send to the operators** next to **Create city file**: it posts the order the form stands for and shows the link to follow it. Without a desk (a bare `cclan site`, or offline) the button is absent and everything works as today.
- The form checks names against the live registry of its own origin when there is one, and against `seed.json` otherwise.
- A view of one order's progress, reached by its link.

### What the desk must never be

These follow from [privacy.md](privacy.md) and are the reason for this shape:

- **It holds no key and no credential.** No token for the repository, no ssh key, no clan secret. Taking over the desk yields the contacts of orders still waiting and the ability to add junk orders, and nothing else.
- **It cannot change the federation.** Orders become cities only when an operator runs a command in the repository. The desk has no path to `cities/`.
- **It publishes nothing an organizer did not make public.** `contact` and `note` are in the inbox (a directory only the desk's user and root can read) and then in the city file, as today; they never reach the registry or the progress answer.
- **It is not needed for anything else.** If the desk is down, the site, the registry and every city keep working, and orders can still arrive as a `.tar` or a file.

Against abuse: a size limit, a limit per address and per day, a cap on orders waiting, and the same validation as the CLI before anything is stored. Operators decline what is left.

## 4. Other shapes considered

| Shape | For | Against |
| --- | --- | --- |
| **A. Inbox on the portal (proposed)** | No key on a public machine; works for a private repository; contacts stay private; one binary | One small service to run and back up; operators must look at the inbox |
| **B. A pull request per order** | Review, discussion and history for free; "submitted" is a PR | The server needs a token that can write to the repository; contacts in a PR are as public as the repository; tied to one forge |
| **C. No server: the page opens a pre-filled issue or mail** | Nothing to run | The organizer needs an account on the forge; contacts are public; no name check or progress beyond the registry |
| **D. The old order site, kept as a separate program** | Exists | A second code base that validates orders differently from `cclan city new`, which is how the two drifted apart before |

C is worth building first if the desk waits: it is a link, and it makes the page useful for orders today.

## 5. Steps

1. **Publish the real registry.** Serve zuzalu.ink through `@cclan/portal` from the real federation repository, so `/.well-known/cclan/registry.json` exists. The page checks names against it. No desk yet.
2. **The desk and the operator's commands.** `cclan desk`, `cclan order ls/show/accept/decline`, a NixOS service and the `desk` key in the portal block; **Send to the operators** in the page.
3. **Following an order.** `GET /api/orders/<id>` and its view in the page.
4. **Telling people.** Operators learn of a new order, and organizers of a change, without polling. Out of scope until 2 and 3 are in use.

## 6. Open decisions

1. **Where an order waits**: the inbox (A), pull requests (B), or a link with no server (C)? The proposal is A, with C as a first step if wanted.
2. **The federation repository of zuzalu.ink.** Step 1 needs the real one in spec version 3. Is it public or private? B and C put contacts where the repository is.
3. **How far a deploy goes on its own.** The proposal stops at the operator: accepting an order and deploying it are commands a person runs. Should a city on a shared node that needs no API keys deploy from CI once its order is accepted?
4. **Proof of who orders.** Is a contact enough for a first version, or must an order be signed by the coordinator's did:zu before it is stored?
5. **`api` in the portal block** names an app block (an OCI image) today. The desk as part of cclan needs a key of its own (`desk = true`), which is an addition to spec version 3.

## 7. Elsewhere in the documentation

Sections 5 to 7, 9 and 13 of [architecture.md](architecture.md) still describe the nodes of V0.2. Section 13 names a pico-style ssh entrance (`ssh apply.zuzalu.ink new < order.json`) as the next step; this proposal is the same idea over HTTPS, because the organizer's tool is the page. Once the decisions above are made, those sections and this one should become one description.
