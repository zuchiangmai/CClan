# @cclan/sibian: a sibian-os node, the server a city lives on.
#
# What scripts/node/setup.sh and install.sh do imperatively on Debian, as
# NixOS configuration: serve.py with its pages (from the federation's
# sibian-os flake input), the iroh relay it forwards /relay to, Caddy in
# front of both, the systemd hardening of site.service, and hub-data under
# /var/lib/sibian with the operator files serve.py reads:
#
#   base.txt      the node's own domain, when it is a door for several cities
#   home.txt      the city the node's domain belongs to, once it is founded
#   founders.txt  who may found a city here (cleared once their city exists)
#   reserved.txt, blocked.txt, ai.txt, stt.txt, pages.txt
#   tlog/witnesses.json, tlog/watch.json   the federation's other nodes
#
# The transparency-log keys are a clan vars generator, so every node knows
# the others' verifier keys before they start and they cosign each other's
# checkpoints from the first minute (server/tlog.py, C2SP tlog-witness).
{ ... }:
{
  _class = "clan.service";
  manifest.name = "@cclan/sibian";
  manifest.description = "A sibian-os node: serve.py, its pages, the iroh relay and Caddy, with hub-data kept by clan";
  manifest.categories = [ "Social" ];
  manifest.readme = builtins.readFile ./README.md;
  manifest.exports.out = [ "endpoints" ];

  roles.node = {
    description = "Runs serve.py for the cities placed on this machine.";
    interface =
      { lib, ... }:
      let
        inherit (lib) mkOption types;
        strs = mkOption {
          type = types.listOf types.str;
          default = [ ];
        };
      in
      {
        options = {
          input = mkOption {
            type = types.str;
            default = "sibian-os";
            description = "Flake input of the federation that holds the sibian-os source.";
          };
          npmDepsHash = mkOption {
            type = types.str;
            default = "";
            description = "Hash of sibian-os's npm dependencies, `[sibian] npm_deps_hash` in cclan.toml.";
          };
          domain = mkOption {
            type = types.str;
            description = "Where the node answers.";
          };
          origin = mkOption {
            type = types.str;
            description = "Transparency-log origin. Fixed once the node has started; a new origin is a new log.";
          };
          hosts = strs // {
            description = "Every domain Caddy serves for this node: its own and those of its cities.";
          };
          base = strs // {
            description = "base.txt: the node's own domains when it is a door (shared nodes).";
          };
          home = mkOption {
            type = types.str;
            default = "";
            description = "home.txt: the city number the node's domain belongs to.";
          };
          founders = strs // {
            description = "founders.txt: identity numbers that may found a city here.";
          };
          reserved = strs;
          blocked = strs;
          ai = strs;
          stt = strs;
          keys = mkOption {
            type = types.listOf (
              types.enum [
                "deepseek"
                "openrouter"
                "soniox"
              ]
            );
            default = [ ];
            description = "Server-wide API keys, asked once by clan vars.";
          };
          pages = mkOption {
            type = types.str;
            default = "";
            description = "pages.txt: the https origin for people's code sites.";
          };
          quorum = mkOption {
            type = types.int;
            default = 0;
          };
          witnesses = mkOption {
            type = types.listOf (types.attrsOf types.str);
            default = [ ];
            description = "Who cosigns this node's checkpoints: [{ name, url, vkey }].";
          };
          watch = mkOption {
            type = types.listOf (types.attrsOf types.str);
            default = [ ];
            description = "Whose checkpoints this node cosigns: [{ origin, vkey }].";
          };
          cities = mkOption {
            type = types.listOf (types.attrsOf types.str);
            default = [ ];
            description = "The cities placed here, for /var/lib/sibian/hub-data/cclan.json.";
          };
          env = mkOption {
            type = types.attrsOf types.str;
            default = { };
            description = "SIBIAN_* settings of serve.py.";
          };
          port = mkOption {
            type = types.port;
            default = 8000;
          };
        };
      };

    perInstance =
      { settings, mkExports, ... }:
      {
        exports = mkExports { endpoints.hosts = settings.hosts; };

        nixosModule =
          {
            config,
            lib,
            pkgs,
            inputs ? { },
            ...
          }:
          let
            cfg = config.cclan.sibian;
            sibian = cfg.package;
            share = "${sibian}/${sibian.share}";
            python = sibian.python;
            iroh = pkgs.callPackage ../sibian/iroh-relay.nix { version = sibian.irohVersion; };
            home = "/var/lib/sibian";
            keep = "${home}/hub-data";
            log = config.clan.core.vars.generators.sibian-log;
            keyGen = config.clan.core.vars.generators.sibian-keys;
            conf = pkgs.writeText "sibian-node.json" (
              builtins.toJSON {
                logKey = log.files."log.json".path;
                inherit (settings)
                  base
                  home
                  founders
                  reserved
                  blocked
                  ai
                  stt
                  pages
                  quorum
                  witnesses
                  watch
                  ;
                keys = lib.listToAttrs (
                  map (k: lib.nameValuePair "${k}.key" keyGen.files."${k}.key".path) settings.keys
                );
                about = {
                  inherit (settings)
                    domain
                    origin
                    hosts
                    cities
                    ;
                };
              }
            );
            tool =
              name: script:
              pkgs.writeShellScriptBin name ''
                export SIBIAN_SERVER=${share}
                exec ${python}/bin/python3 ${script} "$@"
              '';
          in
          {
            options.cclan.sibian.package = lib.mkOption {
              type = lib.types.package;
              default =
                if inputs ? ${settings.input} then
                  pkgs.callPackage ../sibian/package.nix (
                    {
                      src = inputs.${settings.input};
                    }
                    // lib.optionalAttrs (settings.npmDepsHash != "") { inherit (settings) npmDepsHash; }
                  )
                else
                  throw "@cclan/sibian: add the sibian-os source as flake input `${settings.input}` (see the federation's flake.nix), or set cclan.sibian.package";
              defaultText = lib.literalMD "sibian-os built from the federation's `${settings.input}` flake input";
              description = "The sibian-os build this node runs.";
            };

            config = {
              users.users.sibian = {
                isSystemUser = true;
                group = "sibian";
                inherit home;
              };
              users.groups.sibian = { };

              clan.core.vars.generators.sibian-log = {
                files."log.json" = {
                  secret = true;
                  owner = "sibian";
                  group = "sibian";
                };
                files."log.vkey".secret = false;
                files."witness.vkey".secret = false;
                # A new origin would be a new log: regenerate only when it changes.
                validation.origin = settings.origin;
                runtimeInputs = [ python ];
                script = ''
                  python3 ${../sibian/logkey.py} ${lib.escapeShellArg settings.origin} "$out"
                '';
              };

              clan.core.vars.generators.sibian-keys = lib.mkIf (settings.keys != [ ]) {
                prompts = lib.genAttrs settings.keys (k: {
                  description = "${k} API key the node ${settings.domain} lends to cities without their own";
                  type = "hidden";
                  persist = false;
                });
                files = lib.genAttrs (map (k: "${k}.key") settings.keys) (_: {
                  secret = true;
                  owner = "sibian";
                  group = "sibian";
                });
                script = lib.concatMapStrings (k: ''
                  cp "$prompts/${k}" "$out/${k}.key"
                '') settings.keys;
              };

              systemd.services.sibian = {
                description = "Sibian OS node ${settings.domain} (serve.py)";
                wants = [
                  "network-online.target"
                  "sibian-iroh-relay.service"
                ];
                after = [ "network-online.target" ];
                wantedBy = [ "multi-user.target" ];
                restartTriggers = [ conf ];
                environment = settings.env // {
                  SIBIAN_SITE = "${share}/site";
                  SIBIAN_LOG_ORIGIN = settings.origin;
                  SIBIAN_IROH_RELAY = "127.0.0.1:3340";
                  PYTHONDONTWRITEBYTECODE = "1";
                  HOME = home;
                };
                serviceConfig = {
                  # serve.py sends READY=1 once it has read hub-data and listens.
                  Type = "notify";
                  User = "sibian";
                  Group = "sibian";
                  StateDirectory = "sibian";
                  StateDirectoryMode = "0700";
                  ExecStartPre = "${python}/bin/python3 ${../sibian/prepare.py} ${conf} ${keep}";
                  ExecStart = "${python}/bin/python3 ${share}/serve.py ${toString settings.port} --keep ${keep}";
                  Restart = "always";
                  RestartSec = 2;
                  TimeoutStartSec = 300;
                  LimitNOFILE = 65536;
                  # The hardening of scripts/node/site.service.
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
                  SystemCallFilter = [ "@system-service" ];
                  SystemCallErrorNumber = "EPERM";
                  CapabilityBoundingSet = "";
                  UMask = "0077";
                };
              };

              systemd.services.sibian-iroh-relay = {
                description = "iroh relay for same-network transfer (serve.py forwards /relay here)";
                after = [ "network.target" ];
                wantedBy = [ "multi-user.target" ];
                serviceConfig = {
                  ExecStart = "${lib.getExe iroh} --config-path ${share}/server/iroh-relay.toml";
                  DynamicUser = true;
                  StateDirectory = "sibian-iroh";
                  WorkingDirectory = "/var/lib/sibian-iroh";
                  Restart = "always";
                  RestartSec = 2;
                  NoNewPrivileges = true;
                  ProtectSystem = "strict";
                  ProtectHome = true;
                };
              };

              # Caddy is the only listener on 80/443 (@cclan/base); its
              # defaults are what serve.py needs: WebSockets pass through,
              # X-Forwarded-For is the peer it saw, no timeout on long polls.
              services.caddy = {
                enable = true;
                virtualHosts = lib.genAttrs settings.hosts (_: {
                  extraConfig = "reverse_proxy 127.0.0.1:${toString settings.port}";
                });
              };

              # Records, sites and recordings: nightly to the commons vault.
              clan.core.state.sibian.folders = [ keep ];

              environment.systemPackages = [
                (tool "sibian-cities" ../sibian/cities.py)
                (tool "sibian-status" "${share}/scripts/node/status.py")
                (tool "sibian-audit" "${share}/scripts/node/audit.py")
              ];
              environment.etc."cclan/sibian.json".source = conf;
            };
          };
      };
  };
}
