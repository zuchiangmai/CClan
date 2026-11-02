{
  description = "CClan: declarative deployment for a federation of city-states, built on clan";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";

  outputs =
    { self, nixpkgs }:
    let
      systems = [
        "x86_64-linux"
        "aarch64-linux"
        "aarch64-darwin"
        "x86_64-darwin"
      ];
      forAll = f: nixpkgs.lib.genAttrs systems (system: f nixpkgs.legacyPackages.${system});
    in
    {
      packages = forAll (pkgs: {
        cclan = pkgs.callPackage ./nix/package.nix { };
        default = self.packages.${pkgs.stdenv.hostPlatform.system}.cclan;
      });

      apps = forAll (pkgs: {
        default = {
          type = "app";
          program = nixpkgs.lib.getExe self.packages.${pkgs.stdenv.hostPlatform.system}.cclan;
        };
      });

      devShells = forAll (pkgs: {
        default = pkgs.mkShell {
          packages = [
            pkgs.go
            pkgs.gopls
          ];
        };
      });

      # clan services, resolved by inventory instances with
      # `module.input = "cclan"` in a federation that has this flake as input.
      clan.modules = {
        "@cclan/base" = ./nix/services/base.nix;
        "@cclan/pds" = ./nix/services/pds.nix;
        "@cclan/portal" = ./nix/services/portal.nix;
        "@cclan/plc" = ./nix/services/plc.nix;
        "@cclan/app" = ./nix/services/app.nix;
      };

      templates.default = {
        path = ./internal/scaffold/federation;
        description = "A CClan federation: cclan.toml, cities/, clan.nix";
      };

      checks = forAll (pkgs: {
        cclan = self.packages.${pkgs.stdenv.hostPlatform.system}.cclan;
      });
    };
}
