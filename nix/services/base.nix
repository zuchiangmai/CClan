# @cclan/base: the ground every CClan machine stands on.
#
# The compiler puts every machine in this service with its owner, platform
# and time zone. Besides those defaults it enforces one rule: Caddy is the
# only process listening on 80/443. Web blocks register Caddy virtual hosts,
# and anything a clan-core service serves through nginx (monitoring, for
# example) is moved to 127.0.0.1:8080 and published through Caddy, so both
# coexist on one machine and every name gets automatic HTTPS.
{ ... }:
{
  _class = "clan.service";
  manifest.name = "@cclan/base";
  manifest.description = "Platform, time zone, state version and the Caddy gateway for every CClan machine";
  manifest.categories = [ "System" ];
  manifest.readme = builtins.readFile ./README.md;

  roles.default = {
    description = "Every machine managed by CClan.";
    interface =
      { lib, ... }:
      let
        inherit (lib) mkOption types;
      in
      {
        options = {
          federation = mkOption {
            type = types.str;
            description = "Name of the federation.";
          };
          owner = mkOption {
            type = types.str;
            default = "commons";
            description = "The city that owns the machine, or `commons`.";
          };
          system = mkOption {
            type = types.enum [
              "x86_64-linux"
              "aarch64-linux"
            ];
            default = "x86_64-linux";
            description = "Platform, used until nixos-facter reports the real one.";
          };
          timezone = mkOption {
            type = types.str;
            default = "UTC";
            description = "IANA time zone of the owning city.";
          };
          acmeEmail = mkOption {
            type = types.str;
            description = "Account email for the certificates Caddy obtains.";
          };
        };
      };

    perInstance =
      { settings, ... }:
      {
        nixosModule =
          { config, lib, ... }:
          let
            nginxHosts = lib.filterAttrs (name: _: lib.hasInfix "." name) config.services.nginx.virtualHosts;
          in
          lib.mkMerge [
            {
              nixpkgs.hostPlatform = lib.mkDefault settings.system;
              time.timeZone = lib.mkDefault settings.timezone;
              clan.core.settings.state-version.enable = lib.mkDefault true;

              environment.etc."cclan/machine.json".text = builtins.toJSON {
                inherit (settings) federation owner;
              };

              services.caddy.email = lib.mkDefault settings.acmeEmail;
              networking.firewall.allowedTCPPorts = lib.mkIf config.services.caddy.enable [
                80
                443
              ];

              # nginx goes behind Caddy.
              services.nginx = lib.mkIf config.services.nginx.enable {
                defaultListenAddresses = [ "127.0.0.1" ];
                defaultHTTPListenPort = 8080;
              };
            }
            {
              services.caddy = lib.mkIf (config.services.nginx.enable && nginxHosts != { }) {
                enable = true;
                virtualHosts = lib.mapAttrs (_: _: {
                  extraConfig = "reverse_proxy 127.0.0.1:8080";
                }) nginxHosts;
              };
            }
          ];
      };
  };
}
