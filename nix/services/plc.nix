# @cclan/plc: the federation's DID directory (did:plc, or a fork like did:zu).
#
# Runs the did-method-plc server image with podman next to a local
# PostgreSQL managed by clan.core.postgresql, so `clan backups` dumps it.
# The server reads its database credentials as JSON (DB_CREDS_JSON) and
# migrates on start (ENABLE_MIGRATIONS), as packages/server/service/index.js
# in did-method-plc expects.
{ ... }:
{
  _class = "clan.service";
  manifest.name = "@cclan/plc";
  manifest.description = "The federation's DID PLC directory, with PostgreSQL and backups";
  manifest.categories = [ "Social" ];
  manifest.readme = builtins.readFile ./README.md;
  manifest.exports.out = [ "endpoints" ];

  roles.server = {
    description = "Runs the directory.";
    interface =
      { lib, ... }:
      let
        inherit (lib) mkOption types;
      in
      {
        options = {
          hostname = mkOption { type = types.str; };
          image = mkOption {
            type = types.str;
            description = "OCI image of the PLC server.";
          };
          port = mkOption {
            type = types.port;
            default = 2582;
          };
          version = mkOption {
            type = types.nullOr types.str;
            default = null;
            description = "Reported as PLC_VERSION.";
          };
        };
      };

    perInstance =
      { settings, mkExports, ... }:
      {
        exports = mkExports { endpoints.hosts = [ settings.hostname ]; };

        nixosModule =
          {
            config,
            lib,
            pkgs,
            ...
          }:
          let
            db = "cclan_plc";
            container = "cclan-plc";
            generator = config.clan.core.vars.generators.cclan-plc;
          in
          {
            clan.core.postgresql = {
              enable = true;
              users.${db} = { };
              databases.${db} = {
                create.options.OWNER = db;
                restore.stopOnRestore = [ "podman-${container}.service" ];
              };
            };

            clan.core.vars.generators.cclan-plc = {
              files.db-password = { };
              files.admin-secret = { };
              files.env = { };
              runtimeInputs = [
                pkgs.openssl
                pkgs.coreutils
              ];
              script = ''
                openssl rand -hex 24 | tr -d '\n' > "$out/db-password"
                openssl rand -hex 32 | tr -d '\n' > "$out/admin-secret"
                creds='{"username":"${db}","password":"'"$(cat "$out/db-password")"'","host":"127.0.0.1","port":"5432","database":"${db}"}'
                {
                  echo "DB_CREDS_JSON=$creds"
                  echo "DB_MIGRATE_CREDS_JSON=$creds"
                  echo "ADMIN_SECRET=$(cat "$out/admin-secret")"
                } > "$out/env"
              '';
            };

            systemd.services."${container}-db-password" = {
              description = "Give the PLC database role its password from clan vars";
              after = [ "postgresql.service" ];
              requires = [ "postgresql.service" ];
              before = [ "podman-${container}.service" ];
              requiredBy = [ "podman-${container}.service" ];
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

            virtualisation.oci-containers = {
              backend = "podman";
              containers.${container} = {
                image = settings.image;
                environment = {
                  PORT = toString settings.port;
                  ENABLE_MIGRATIONS = "true";
                }
                // lib.optionalAttrs (settings.version != null) { PLC_VERSION = settings.version; };
                environmentFiles = [ generator.files.env.path ];
                extraOptions = [ "--network=host" ];
              };
            };

            services.caddy = {
              enable = true;
              virtualHosts.${settings.hostname}.extraConfig = "reverse_proxy 127.0.0.1:${toString settings.port}";
            };
          };
      };
  };
}
