# Evaluates the NixOS configuration @cclan/pol gives one machine, without
# clan-core: the clan options it uses (vars generators, state folders) are
# stubbed, and the pol build is a stand-in, so nothing is fetched or built.
# It checks that the settings `cclan gen` writes type-check against the
# service's interface and that every unit, user, vars generator and Caddy
# site comes out as intended.
#
#   nix-instantiate --eval --strict --json tests/pol-module.nix \
#     --arg clanJson ./examples/zuzalu/cclan/clan.json --argstr machine zuzalu-sg1
{
  pkgs ? import <nixpkgs> { },
  clanJson ? ../examples/zuzalu/cclan/clan.json,
  machine ? "zuzalu-sg1",
}:
let
  inherit (pkgs) lib;
  service = import ../nix/services/pol.nix { };
  raw = (builtins.fromJSON (builtins.readFile clanJson)).inventory.instances.cclan-pol.roles.node.machines.${machine}.settings;
  settings =
    (lib.evalModules {
      modules = [
        service.roles.node.interface
        { config = raw; }
      ];
    }).config;
  module =
    (service.roles.node.perInstance {
      inherit settings;
      mkExports = x: x;
    }).nixosModule;
  fakePol =
    pkgs.runCommand "pol-stand-in"
      {
        passthru = {
          nodejs = pkgs.nodejs_22;
          share = "share/pol";
          irohVersion = "1.3.0";
          directory = settings.directory;
        };
      }
      "mkdir -p $out/share/pol/site";
  clanStub =
    { lib, ... }:
    {
      options.clan.core.vars.generators = lib.mkOption {
        type = lib.types.attrsOf (
          lib.types.submodule (
            { name, ... }:
            {
              freeformType = lib.types.attrsOf lib.types.anything;
              options.files = lib.mkOption {
                type = lib.types.attrsOf (
                  lib.types.submodule (
                    { name, ... }@file:
                    {
                      freeformType = lib.types.attrsOf lib.types.anything;
                      options.path = lib.mkOption {
                        type = lib.types.str;
                        default = "/run/secrets/vars/${file.name}";
                      };
                    }
                  )
                );
                default = { };
              };
            }
          )
        );
        default = { };
      };
      options.clan.core.state = lib.mkOption {
        type = lib.types.attrsOf (lib.types.attrsOf lib.types.anything);
        default = { };
      };
    };
  os = import (pkgs.path + "/nixos/lib/eval-config.nix") {
    system = pkgs.stdenv.hostPlatform.system;
    modules = [
      clanStub
      module
      {
        cclan.pol.package = fakePol;
        boot.loader.grub.enable = false;
        fileSystems."/" = {
          device = "/dev/vda";
          fsType = "ext4";
        };
        system.stateVersion = "25.11";
      }
    ];
  };
  cfg = os.config;
  units = lib.filterAttrs (n: _: lib.hasPrefix "pol-" n) cfg.systemd.services;
in
{
  cities = map (c: c.name) settings.cities;
  units = lib.mapAttrs (_: u: {
    inherit (u.serviceConfig) ExecStart;
    user = u.serviceConfig.User or "dynamic";
    env = u.serviceConfig.EnvironmentFile or null;
  }) units;
  users = lib.attrNames (lib.filterAttrs (n: _: lib.hasPrefix "pol-" n) cfg.users.users);
  generators = lib.mapAttrs (_: g: lib.attrNames g.prompts) cfg.clan.core.vars.generators;
  state = lib.mapAttrs (_: s: s.folders) cfg.clan.core.state;
  caddy = lib.mapAttrs (_: v: v.extraConfig) cfg.services.caddy.virtualHosts;
  caddyGlobal = cfg.services.caddy.globalConfig;
  # Forces every unit file to be written: a type error anywhere fails here.
  system = cfg.system.build.toplevel.drvPath;
}
