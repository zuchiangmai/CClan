# @cclan/pds: where a city's citizens live.
#
# Runs the atproto PDS from nixpkgs (services.bluesky-pds) behind Caddy.
# The PDS host gets an ordinary certificate; every handle under the city's
# handle domains (alice.4seas.xyz) gets one on demand, after the PDS confirms
# through /tls-check that the handle exists, exactly as the upstream PDS
# installer does. Secrets come from a clan vars generator, so nobody ever
# types or copies a PDS secret.
{ ... }:
{
  _class = "clan.service";
  manifest.name = "@cclan/pds";
  manifest.description = "An atproto PDS for a city's citizens, with on-demand TLS for their handles";
  manifest.categories = [ "Social" ];
  manifest.readme = builtins.readFile ./README.md;
  manifest.exports.out = [ "endpoints" ];

  roles.server = {
    description = "Runs the city's PDS. One per machine.";
    interface =
      { lib, ... }:
      let
        inherit (lib) mkOption types;
        str = default: mkOption {
          type = types.str;
          inherit default;
        };
      in
      {
        options = {
          hostname = mkOption {
            type = types.str;
            description = "Public hostname of the PDS, e.g. pol.4seas.xyz.";
          };
          handles = mkOption {
            type = types.listOf types.str;
            description = "Handle suffixes served by this PDS, e.g. [ \".4seas.xyz\" ].";
          };
          port = mkOption {
            type = types.port;
            default = 3000;
          };
          invites = mkOption {
            type = types.enum [
              "required"
              "open"
            ];
            default = "required";
          };
          contact = mkOption {
            type = types.nullOr types.str;
            default = null;
          };
          blobLimitMB = mkOption {
            type = types.nullOr types.ints.positive;
            default = null;
          };
          didMethod = mkOption {
            type = types.str;
            default = "plc";
            description = "DID method of the federation's directory; anything but plc needs a PDS build that mints it.";
          };
          plc = str "https://plc.directory";
          appview = str "https://api.bsky.app";
          appviewDid = str "did:web:api.bsky.app";
          reportService = str "https://mod.bsky.app";
          reportServiceDid = str "did:plc:ar7c4by46qjdydhdevvrndac";
          crawlers = mkOption {
            type = types.listOf types.str;
            default = [ "https://bsky.network" ];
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
            port = toString settings.port;
            generator = config.clan.core.vars.generators.cclan-pds;
            stock = config.services.bluesky-pds.package.outPath == pkgs.bluesky-pds.outPath;
          in
          {
            clan.core.vars.generators.cclan-pds = {
              files.jwt-secret = { };
              files.admin-password = { };
              files.plc-rotation-key = { };
              files.env = { };
              runtimeInputs = [
                pkgs.openssl
                pkgs.coreutils
              ];
              # The rotation key is a raw secp256k1 scalar in hex, cut out of
              # the DER encoding the same way the upstream installer does.
              script = ''
                openssl rand -hex 32 | tr -d '\n' > "$out/jwt-secret"
                openssl rand -hex 16 | tr -d '\n' > "$out/admin-password"
                openssl ecparam -name secp256k1 -genkey -noout -outform DER \
                  | tail -c +8 | head -c 32 | od -An -v -tx1 | tr -d ' \n' > "$out/plc-rotation-key"
                {
                  echo "PDS_JWT_SECRET=$(cat "$out/jwt-secret")"
                  echo "PDS_ADMIN_PASSWORD=$(cat "$out/admin-password")"
                  echo "PDS_PLC_ROTATION_KEY_K256_PRIVATE_KEY_HEX=$(cat "$out/plc-rotation-key")"
                } > "$out/env"
              '';
            };

            services.bluesky-pds = {
              enable = true;
              pdsadmin.enable = true;
              environmentFiles = [ generator.files.env.path ];
              settings = {
                PDS_HOSTNAME = settings.hostname;
                PDS_PORT = settings.port;
                PDS_SERVICE_HANDLE_DOMAINS = lib.concatStringsSep "," settings.handles;
                PDS_INVITE_REQUIRED = if settings.invites == "required" then "true" else "false";
                PDS_DID_PLC_URL = settings.plc;
                PDS_BSKY_APP_VIEW_URL = settings.appview;
                PDS_BSKY_APP_VIEW_DID = settings.appviewDid;
                PDS_REPORT_SERVICE_URL = settings.reportService;
                PDS_REPORT_SERVICE_DID = settings.reportServiceDid;
                PDS_CRAWLERS = lib.concatStringsSep "," settings.crawlers;
              }
              // lib.optionalAttrs (settings.contact != null) {
                PDS_CONTACT_EMAIL_ADDRESS = settings.contact;
              }
              // lib.optionalAttrs (settings.blobLimitMB != null) {
                PDS_BLOB_UPLOAD_LIMIT = toString (settings.blobLimitMB * 1024 * 1024);
              };
            };

            services.caddy = {
              enable = true;
              globalConfig = ''
                on_demand_tls {
                  ask http://127.0.0.1:${port}/tls-check
                }
              '';
              virtualHosts = {
                ${settings.hostname}.extraConfig = "reverse_proxy 127.0.0.1:${port}";
              }
              // lib.genAttrs (map (h: "*${h}") settings.handles) (_: {
                extraConfig = ''
                  tls {
                    on_demand
                  }
                  reverse_proxy 127.0.0.1:${port}
                '';
              });
            };

            clan.core.state.cclan-pds.folders = [ config.services.bluesky-pds.settings.PDS_DATA_DIRECTORY ];

            warnings = lib.optional (settings.didMethod != "plc" && stock) ''
              @cclan/pds on ${config.networking.hostName}: the federation uses did:${settings.didMethod},
              but services.bluesky-pds.package is the stock nixpkgs PDS, which only mints did:plc.
              Point services.bluesky-pds.package at a PDS build for did:${settings.didMethod}.
            '';
          };
      };
  };
}
