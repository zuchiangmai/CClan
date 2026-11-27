# clan.nix
#
# `cclan gen --write` compiles cclan.toml and cities/*.toml into
# cclan/clan.json, which is imported here. This file is yours: anything clan
# understands can go below and is merged with what cclan generates.
{
  imports = [ (builtins.fromJSON (builtins.readFile ./cclan/clan.json)) ];

  # NixOS configuration for one machine, e.g. a node on a pol branch:
  #
  # machines."zuzalu-sg1" = { inputs, pkgs, ... }: {
  #   cclan.pol.package = inputs.cclan.lib.pol pkgs {
  #     src = inputs.pol-next;
  #     npmDepsHash = "sha256-...";
  #     directory = "https://plc.zuzalu.ink";
  #   };
  # };
}
