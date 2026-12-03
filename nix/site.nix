# cclan for the browser, served by Caddy from a NixOS machine: the same
# static site the pages workflow publishes (`cclan site`), at a domain of the
# federation's own, e.g. cclan.zuzalu.ink. Any NixOS configuration can import
# it, a clan machine or not:
#
#   imports = [ inputs.cclan.nixosModules.site ];
#   services.cclan-site = { enable = true; hostName = "cclan.zuzalu.ink"; };
#
# Caddy gets the certificate on its own once the name points at the machine.
# The site runs entirely in the visitor's browser: nothing here executes
# commands, holds keys or keeps state.
self:
{ config, lib, pkgs, ... }:
let
  cfg = config.services.cclan-site;
  inherit (lib) mkEnableOption mkIf mkOption types;
in
{
  options.services.cclan-site = {
    enable = mkEnableOption "cclan for the browser as a static site";
    hostName = mkOption {
      type = types.str;
      example = "cclan.zuzalu.ink";
      description = "The domain the site answers on; its DNS record must point at this machine.";
    };
    package = mkOption {
      type = types.package;
      default = self.packages.${pkgs.stdenv.hostPlatform.system}.site;
      defaultText = lib.literalExpression "cclan.packages.\${system}.site";
      description = ''
        The site: the output of `cclan site`. The default carries the example
        federation; build one with your own federation (`cclan -C <repo> site
        <dir> --write`, or a runCommand like the flake's) to start visitors there.
      '';
    };
  };

  config = mkIf cfg.enable {
    services.caddy.enable = true;
    networking.firewall.allowedTCPPorts = [ 80 443 ];
    services.caddy.virtualHosts.${cfg.hostName}.extraConfig = ''
      root * ${cfg.package}
      encode zstd gzip
      # The store gives every file the same mtime, so Caddy's validators
      # cannot tell two versions apart: no validators, always revalidate.
      # The service worker keeps the site between versions, and a new sw.js
      # (its cache name is a hash of every file) fetches the new one; browsers
      # check sw.js itself past the HTTP cache.
      header {
        -ETag
        -Last-Modified
        Cache-Control "no-cache"
        Strict-Transport-Security "max-age=31536000"
        X-Content-Type-Options "nosniff"
        Referrer-Policy "no-referrer"
        Content-Security-Policy "frame-ancestors 'none'"
        Cross-Origin-Opener-Policy "same-origin"
      }
      file_server
    '';
  };
}
