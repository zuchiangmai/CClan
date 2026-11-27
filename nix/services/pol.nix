# @cclan/pol: the pol V0.3 cities of one machine.
#
# pol runs one city per host process, so a machine that holds several
# cities runs several hosts side by side. For each city cclan compiles:
#
#   pol-<city>.service        node apps/cli/src/main.ts --profile host --patch <layer>
#                             as its own user, data in /var/lib/pol/<city>
#   pol-<city>-relay.service  iroh-relay 1.3.0 on 127.0.0.1:<relayPort>, letting in
#                             only endpoints the host holds a card for
#   Caddy                     the city's domains: /.well-known/* to the host,
#                             /relay and /ping to the relay, the page from site/;
#                             and <name>.<domain> for handles, when they are on
#
# The layer is the same JSON patch format as pol's
# deploy/zuchiangmai.com/layer.json, written by `cclan gen`. Secrets never
# appear in it: the API keys of a city's services are clan vars prompts
# (asked once, hidden, empty allowed) handed to the host as an
# EnvironmentFile, and the city's own keys (city.json) are made by the host
# itself on first start, inside its state directory, which clan backs up.
{ ... }:
{
  _class = "clan.service";
  manifest.name = "@cclan/pol";
  manifest.description = "pol V0.3 city hosts, their iroh relays and Caddy, with API keys in clan vars";
  manifest.categories = [ "Social" ];
  manifest.readme = builtins.readFile ./README.md;
  manifest.exports.out = [ "endpoints" ];

  roles.node = {
    description = "Runs one pol host per city placed on this machine.";
    interface =
      { lib, ... }:
      let
        inherit (lib) mkOption types;
      in
      {
        options = {
          input = mkOption {
            type = types.str;
            default = "pol";
            description = "Flake input of the federation that holds the pol V0.3 source.";
          };
          npmDepsHash = mkOption {
            type = types.str;
            default = "";
            description = "Hash of pol's npm dependencies, `[pol] npm_deps_hash` in cclan.toml.";
          };
          directory = mkOption {
            type = types.str;
            default = "https://plc.zuzalu.ink";
            description = "The did:zu directory the page is built for and the cities register with.";
          };
          cities = mkOption {
            default = [ ];
            description = "The cities this machine runs, as `cclan gen` compiles them.";
            type = types.listOf (
              types.submodule {
                options = {
                  name = mkOption { type = types.strMatching "[a-z0-9][a-z0-9-]*[a-z0-9]"; };
                  domain = mkOption { type = types.str; };
                  hosts = mkOption {
                    type = types.listOf types.str;
                    description = "The domain and its aliases.";
                  };
                  port = mkOption { type = types.port; };
                  relayPort = mkOption { type = types.port; };
                  handles = mkOption {
                    type = types.bool;
                    default = false;
                    description = "Answer <name>.<domain> for every resident name (pol garden.domain).";
                  };
                  keys = mkOption {
                    type = types.listOf (types.strMatching "[A-Z_][A-Z0-9_]*");
                    default = [ ];
                    description = "Environment variables of the city's services, asked once by clan vars.";
                  };
                  layer = mkOption {
                    type = types.attrsOf types.anything;
                    description = "The pol layer the host starts with.";
                  };
                };
              }
            );
          };
        };
      };

    perInstance =
      { settings, mkExports, ... }:
      {
        exports = mkExports { endpoints.hosts = builtins.concatLists (map (c: c.hosts) settings.cities); };

        nixosModule =
          {
            config,
            lib,
            pkgs,
            inputs ? { },
            ...
          }:
          let
            cfg = config.cclan.pol;
            pol = cfg.package;
            share = "${pol}/${pol.share}";
            site = "${share}/site";
            node = pol.nodejs;
            iroh = pkgs.callPackage ../pol/iroh-relay.nix { version = pol.irohVersion; };
            askPort = 19999;
            handled = lib.filter (c: c.handles) settings.cities;
            user = c: "pol-${c.name}";
            gen = c: "pol-${c.name}-keys";
            layerFile = c: pkgs.writeText "pol-${c.name}-layer.json" (builtins.toJSON c.layer);

            relayConfig =
              c:
              (pkgs.formats.toml { }).generate "pol-${c.name}-relay.toml" {
                enable_relay = true;
                http_bind_addr = "127.0.0.1:${toString c.relayPort}";
                enable_quic_addr_discovery = false;
                enable_metrics = false;
                # A relay that let anyone in would be anyone's free relay:
                # only endpoints the host holds a card for (pol near.ts).
                access.http.url = "http://127.0.0.1:${toString c.port}/.well-known/pol-near/_access";
                limits.client.rx = {
                  bytes_per_second = 2097152;
                  max_burst_bytes = 4194304;
                };
              };

            # The hardening of pol's deploy/zuchiangmai.com/pol.service.
            hardening = {
              NoNewPrivileges = true;
              PrivateTmp = true;
              PrivateDevices = true;
              ProtectSystem = "strict";
              ProtectHome = true;
              ProtectKernelTunables = true;
              ProtectKernelModules = true;
              ProtectKernelLogs = true;
              ProtectControlGroups = true;
              ProtectClock = true;
              ProtectHostname = true;
              RestrictNamespaces = true;
              RestrictRealtime = true;
              RestrictSUIDSGID = true;
              LockPersonality = true;
              RestrictAddressFamilies = [
                "AF_INET"
                "AF_INET6"
                "AF_UNIX"
                "AF_NETLINK"
              ];
              SystemCallArchitectures = "native";
              CapabilityBoundingSet = "";
              UMask = "0077";
              LimitNOFILE = 65536;
            };

            # pol's locations.inc, in Caddy: the host answers /.well-known/
            # (zu-live streams, so no buffering; blobs up to 100 MiB), the
            # relay /relay and /ping, the page everything else.
            siteConfig = c: ''
              encode gzip
              @access path /.well-known/pol-near/_access
              respond @access 404
              handle /.well-known/* {
                request_body {
                  max_size 110MB
                }
                reverse_proxy 127.0.0.1:${toString c.port} {
                  flush_interval -1
                  transport http {
                    read_timeout 1h
                    write_timeout 1h
                  }
                }
              }
              handle /relay {
                reverse_proxy 127.0.0.1:${toString c.relayPort}
              }
              handle /ping {
                header Cache-Control "no-store"
                reverse_proxy 127.0.0.1:${toString c.relayPort}
              }
              handle /assets/* {
                root * ${site}
                header Cache-Control "public, max-age=31536000, immutable"
                file_server
              }
              handle /market/* {
                root * ${site}
                header Cache-Control "no-cache"
                file_server
              }
              handle {
                root * ${site}
                header Cache-Control "no-cache"
                @manifest path *.webmanifest
                header @manifest Content-Type "application/manifest+json"
                try_files {path} {path}/ /index.html
                file_server
              }
            '';

            # A handle is a name, not a second site (pol handles.conf): its
            # domain only confirms whose it is, everything else goes to the
            # name's page on the city's site.
            handleConfig =
              c:
              let
                label = toString (lib.length (lib.splitString "." c.domain));
              in
              ''
                tls {
                  on_demand
                }
                handle /.well-known/zu-did {
                  header Access-Control-Allow-Origin "*"
                  reverse_proxy 127.0.0.1:${toString c.port}
                }
                handle {
                  redir https://${c.domain}/@{labels.${label}} 302
                }
              '';
            askPattern = lib.concatMapStringsSep "|" (c: lib.replaceStrings [ "." ] [ "[.]" ] c.domain) handled;
          in
          {
            options.cclan.pol.package = lib.mkOption {
              type = lib.types.package;
              default =
                if inputs ? ${settings.input} then
                  pkgs.callPackage ../pol/package.nix (
                    {
                      src = inputs.${settings.input};
                      inherit (settings) directory;
                    }
                    // lib.optionalAttrs (settings.npmDepsHash != "") { inherit (settings) npmDepsHash; }
                  )
                else
                  throw "@cclan/pol: add the pol source as flake input `${settings.input}` (see the federation's flake.nix), or set cclan.pol.package";
              defaultText = lib.literalMD "pol built from the federation's `${settings.input}` flake input";
              description = "The pol V0.3 build every city on this machine runs.";
            };

            config = lib.mkMerge (
              [
                {
                  services.caddy.enable = true;
                  environment.systemPackages = [ node ];
                  environment.etc."cclan/pol.json".text = builtins.toJSON {
                    inherit (settings) directory;
                    cities = map (c: { inherit (c) name domain hosts port relayPort handles; }) settings.cities;
                  };
                }
                (lib.mkIf (handled != [ ]) {
                  # Certificates for <name>.<domain> are fetched when a name is
                  # first asked for, and only for names under a city's domain.
                  services.caddy.globalConfig = ''
                    on_demand_tls {
                      ask http://127.0.0.1:${toString askPort}/
                    }
                  '';
                  services.caddy.virtualHosts."http://127.0.0.1:${toString askPort}".extraConfig = ''
                    bind 127.0.0.1
                    @handle expression `{query.domain}.matches("^[a-z0-9]([a-z0-9-]*[a-z0-9])?[.](${askPattern})$")`
                    respond @handle 200
                    respond 404
                  '';
                })
              ]
              ++ map (
                c:
                let
                  envFile = config.clan.core.vars.generators.${gen c}.files.env.path;
                in
                {
                  users.users.${user c} = {
                    isSystemUser = true;
                    group = user c;
                  };
                  users.groups.${user c} = { };

                  clan.core.vars.generators.${gen c} = lib.mkIf (c.keys != [ ]) {
                    prompts = lib.genAttrs c.keys (k: {
                      description = "${k} for ${c.domain} (leave empty to keep the service off until you have one)";
                      type = "hidden";
                      persist = false;
                    });
                    files.env = {
                      secret = true;
                      owner = user c;
                      group = user c;
                    };
                    script = ''
                      : > "$out/env"
                    ''
                    + lib.concatMapStrings (k: ''
                      if [ -s "$prompts/${k}" ]; then printf '%s=%s\n' ${k} "$(cat "$prompts/${k}")" >> "$out/env"; fi
                    '') c.keys;
                  };

                  systemd.services."pol-${c.name}" = {
                    description = "pol host of https://${c.domain}";
                    wants = [
                      "network-online.target"
                      "pol-${c.name}-relay.service"
                    ];
                    after = [ "network-online.target" ];
                    wantedBy = [ "multi-user.target" ];
                    restartTriggers = [ (layerFile c) ];
                    environment.NODE_ENV = "production";
                    serviceConfig = hardening // {
                      User = user c;
                      Group = user c;
                      StateDirectory = "pol/${c.name}";
                      StateDirectoryMode = "0700";
                      WorkingDirectory = share;
                      ExecStart = "${node}/bin/node apps/cli/src/main.ts --profile host --patch ${layerFile c}";
                      EnvironmentFile = lib.mkIf (c.keys != [ ]) envFile;
                      Restart = "always";
                      RestartSec = 2;
                    };
                  };

                  systemd.services."pol-${c.name}-relay" = {
                    description = "iroh relay of same-network transfer for https://${c.domain}";
                    after = [ "network.target" ];
                    wantedBy = [ "multi-user.target" ];
                    serviceConfig = hardening // {
                      DynamicUser = true;
                      ExecStart = "${lib.getExe iroh} --config-path ${relayConfig c}";
                      Restart = "always";
                      RestartSec = 2;
                    };
                  };

                  services.caddy.virtualHosts.${lib.concatStringsSep ", " c.hosts}.extraConfig = siteConfig c;
                  services.caddy.virtualHosts."*.${c.domain}" = lib.mkIf c.handles {
                    extraConfig = handleConfig c;
                  };

                  # Records, blobs and the city's keys: nightly to the commons vault.
                  clan.core.state."pol-${c.name}".folders = [ "/var/lib/pol/${c.name}" ];
                }
              ) settings.cities
            );
          };
      };
  };
}
