{
  description = "CClan: declarative deployment of pol city-states across many servers, built on clan";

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
        # cclan for the browser as a static site, with the example federation:
        # what the pages workflow publishes.
        site = pkgs.runCommand "cclan-site" {
          nativeBuildInputs = [ self.packages.${pkgs.stdenv.hostPlatform.system}.cclan ];
        } "cclan --offline --no-color -C ${./examples/zuzalu} site $out --write";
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
        "@cclan/pol" = ./nix/services/pol.nix;
        "@cclan/portal" = ./nix/services/portal.nix;
        "@cclan/app" = ./nix/services/app.nix;
      };

      # The static site, served by Caddy at a domain of your own:
      #   imports = [ cclan.nixosModules.site ];
      #   services.cclan-site = { enable = true; hostName = "cclan.example.org"; };
      nixosModules.site = import ./nix/site.nix self;

      # The pol V0.3 build a city runs, from any checkout of it:
      #   cclan.lib.pol pkgs { src = inputs.pol; npmDepsHash = "sha256-..."; directory = "https://plc.zuzalu.ink"; }
      lib.pol = pkgs: args: pkgs.callPackage ./nix/pol/package.nix args;

      templates.default = {
        path = ./internal/scaffold/federation;
        description = "A CClan federation: cclan.toml, cities/, clan.nix, pol as an input";
      };

      checks = forAll (
        pkgs:
        {
          cclan = self.packages.${pkgs.stdenv.hostPlatform.system}.cclan;
          site = self.packages.${pkgs.stdenv.hostPlatform.system}.site;
        }
        // nixpkgs.lib.optionalAttrs pkgs.stdenv.hostPlatform.isLinux {
          # nixosModules.site on a machine: the Caddyfile it writes is valid
          site-caddy =
            let
              machine = nixpkgs.lib.nixosSystem {
                modules = [
                  self.nixosModules.site
                  {
                    nixpkgs.hostPlatform = pkgs.stdenv.hostPlatform.system;
                    services.cclan-site = {
                      enable = true;
                      hostName = "cclan.example.org";
                    };
                    boot.loader.grub.enable = false;
                    fileSystems."/".device = "/dev/null";
                    system.stateVersion = "26.05";
                  }
                ];
              };
            in
            pkgs.runCommand "cclan-site-caddy" { nativeBuildInputs = [ pkgs.caddy ]; } ''
              export HOME=$TMPDIR XDG_DATA_HOME=$TMPDIR XDG_CONFIG_HOME=$TMPDIR
              # the machine's log directory is not in the sandbox
              sed "s|/var/log/caddy|$TMPDIR|" ${machine.config.services.caddy.configFile} > Caddyfile
              caddy validate --adapter caddyfile --config Caddyfile
              cp ${machine.config.services.caddy.configFile} $out
            '';
        }
      );
    };
}
