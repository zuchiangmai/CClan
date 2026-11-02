# @cclan services

clan services that CClan's compiler instantiates from `cclan.toml` and
`cities/*.toml`. They are ordinary `clan.service` modules: a federation can
also use them by hand in its own inventory with `module.input = "cclan"`.

| service         | role      | what it runs                                                      |
|-----------------|-----------|-------------------------------------------------------------------|
| `@cclan/base`   | `default` | platform, time zone, state version; Caddy as the only 80/443 listener |
| `@cclan/pds`    | `server`  | `services.bluesky-pds`, Caddy with on-demand TLS for handles      |
| `@cclan/portal` | `default` | a static site, a redirect, or a page rendered from the spec       |
| `@cclan/plc`    | `server`  | the DID PLC directory image with PostgreSQL                       |
| `@cclan/app`    | `default` | any OCI image with generated secrets, prompts, PostgreSQL, volumes |

Secrets are clan vars generators (`cclan-pds`, `cclan-plc`, `cclan-<instance>`);
databases use `clan.core.postgresql`, so `clan backups create` dumps them.
