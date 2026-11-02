# clan.nix
#
# `cclan gen --write` compiles cclan.toml and cities/*.toml into
# cclan/clan.json, which is imported here. This file is yours: anything clan
# understands can go below and is merged with what cclan generates.
{
  imports = [ (builtins.fromJSON (builtins.readFile ./cclan/clan.json)) ];

  # NixOS configuration for one machine, e.g. a PDS build that mints did:zu:
  #
  # machines."4seas-pol" = { pkgs, ... }: {
  #   services.bluesky-pds.package = pkgs.callPackage ./pkgs/pds-zu.nix { };
  # };
}
