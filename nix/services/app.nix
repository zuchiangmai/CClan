# @cclan/app: any OCI image a community already runs.
#
# This is the bridge from "it runs in docker compose on someone's laptop" to
# a declared, backed-up service: random secrets and typed-in credentials come
# from one clan vars generator, an optional PostgreSQL database is managed by
# clan.core.postgresql (and dumped by `clan backups`), volumes become clan
# state, and Caddy publishes the app under its hostname. Containers use the
# host network and listen on their own port, so they reach PostgreSQL on
# 127.0.0.1 and the firewall keeps them private.
{ ... }:
{
  _class = "clan.service";
  manifest.name = "@cclan/app";
  manifest.description = "A container app with generated secrets, PostgreSQL, backups and a hostname";
  manifest.categories = [ "Utility" ];
  manifest.readme = builtins.readFile ./README.md;
  manifest.exports.out = [ "endpoints" ];

  roles.default = {
    description = "Runs the app on this machine.";
    interface =
      { lib, ... }:
      let
        inherit (lib) mkOption types;
      in
      {
        options = {
          image = mkOption { type = types.str; };
          port = mkOption {
            type = types.nullOr types.port;
            default = null;
            description = "Port the app listens on (host network).";
          };
          hostname = mkOption {
            type = types.nullOr types.str;
            default = null;
          };
          env = mkOption {
            type = types.attrsOf types.str;
            default = { };
          };
          secrets = mkOption {
            type = types.listOf types.str;
            default = [ ];
            description = "Environment variables filled with random values by clan vars.";
          };
          prompts = mkOption {
            type = types.listOf types.str;
            default = [ ];
            description = "Environment variables a steward types in once; kept encrypted.";
          };
          volumes = mkOption {
            type = types.listOf types.str;
            default = [ ];
            description = "Container paths persisted under /var/lib/cclan and backed up.";
          };
          postgres = mkOption {
            type = types.bool;
            default = false;
          };
          postgresScheme = mkOption {
            type = types.str;
            default = "postgresql";
          };
          cmd = mkOption {
            type = types.listOf types.str;
            default = [ ];
          };
        };
      };

    perInstance =
      {
        settings,
        instanceName,
        mkExports,
        ...
      }:
      {
        exports = mkExports {
          endpoints.hosts = if settings.hostname == null then [ ] else [ settings.hostname ];
        };

        nixosModule =
          {
            config,
            lib,
            pkgs,
            ...
          }:
          let
            container = "cclan-${instanceName}";
            unit = "podman-${container}.service";
            db = "cclan_" + lib.replaceStrings [ "-" ] [ "_" ] instanceName;
            stateDir = "/var/lib/cclan/${instanceName}";
            hostPath = v: stateDir + v;
            needsVars = settings.secrets != [ ] || settings.prompts != [ ] || settings.postgres;
            generator = config.clan.core.vars.generators.${container};
          in
          {
            clan.core.vars.generators = lib.mkIf needsVars {
              ${container} = {
                files =
                  lib.genAttrs settings.secrets (_: { })
                  // lib.optionalAttrs settings.postgres { db-password = { }; }
                  // {
                    env = { };
                  };
                prompts = lib.genAttrs settings.prompts (name: {
                  description = "${name} for ${instanceName}";
                  type = "hidden";
                  persist = true;
                });
                runtimeInputs = [
                  pkgs.openssl
                  pkgs.coreutils
                ];
                script = ''
                  ${lib.concatMapStrings (s: ''
                    openssl rand -hex 32 | tr -d '\n' > "$out/${s}"
                  '') settings.secrets}
                  ${lib.optionalString settings.postgres ''
                    openssl rand -hex 24 | tr -d '\n' > "$out/db-password"
                  ''}
                  {
                    ${lib.concatMapStrings (s: ''
                      echo "${s}=$(cat "$out/${s}")"
                    '') settings.secrets}
                    ${lib.concatMapStrings (p: ''
                      echo "${p}=$(cat "$prompts/${p}")"
                    '') settings.prompts}
                    ${lib.optionalString settings.postgres ''
                      echo "DATABASE_URL=${settings.postgresScheme}://${db}:$(cat "$out/db-password")@127.0.0.1:5432/${db}"
                    ''}
                  } > "$out/env"
                '';
              };
            };

            clan.core.postgresql = lib.mkIf settings.postgres {
              enable = true;
              users.${db} = { };
              databases.${db} = {
                create.options.OWNER = db;
                restore.stopOnRestore = [ unit ];
              };
            };

            systemd.services."${container}-db-password" = lib.mkIf settings.postgres {
              description = "Give the ${instanceName} database role its password from clan vars";
              after = [ "postgresql.service" ];
              requires = [ "postgresql.service" ];
              before = [ unit ];
              requiredBy = [ unit ];
              serviceConfig = {
                Type = "oneshot";
                RemainAfterExit = true;
                User = "postgres";
                LoadCredential = "password:${generator.files.db-password.path}";
              };
              script = ''
                ${config.services.postgresql.package}/bin/psql -v ON_ERROR_STOP=1 -tAc \
                  "ALTER ROLE ${db} WITH LOGIN PASSWORD '$(cat "$CREDENTIALS_DIRECTORY/password")'"
              '';
            };

            systemd.tmpfiles.rules = map (v: "d ${hostPath v} 0750 root root -") settings.volumes;
            clan.core.state.${container} = lib.mkIf (settings.volumes != [ ]) {
              folders = map hostPath settings.volumes;
            };

            virtualisation.oci-containers = {
              backend = "podman";
              containers.${container} = {
                image = settings.image;
                environment = settings.env;
                environmentFiles = lib.optional needsVars generator.files.env.path;
                volumes = map (v: "${hostPath v}:${v}:U") settings.volumes;
                cmd = settings.cmd;
                extraOptions = [ "--network=host" ];
              };
            };

            services.caddy = lib.mkIf (settings.hostname != null && settings.port != null) {
              enable = true;
              virtualHosts.${settings.hostname}.extraConfig = "reverse_proxy 127.0.0.1:${toString settings.port}";
            };
          };
      };
  };
}
