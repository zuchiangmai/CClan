{
  description = "A CClan federation of sibian-os city-states, deployed with clan";

  inputs = {
    clan-core.url = "https://git.clan.lol/clan/clan-core/archive/main.tar.gz";
    nixpkgs.follows = "clan-core/nixpkgs";
    cclan.url = "github:kurtpan666/cclan";
    cclan.inputs.nixpkgs.follows = "nixpkgs";
    # The sibian-os source every node runs. Pin it like any input:
    # `nix flake update sibian-os` moves every node to the new revision on
    # the next `cclan up`. A local checkout works too:
    #   sibian-os.url = "git+file:///home/me/src/sibian-os";
    sibian-os.url = "git+https://seed.radicle.xyz/zWQzPAierrUtH1dAY6GViMaWyCJQ.git";
    sibian-os.flake = false;
  };

  outputs =
    {
      self,
      clan-core,
      nixpkgs,
      cclan,
      ...
    }@inputs:
    let
      # The @cclan/* services resolve through the `cclan` input above;
      # @cclan/sibian finds the sibian-os source through `inputs`.
      clan = clan-core.lib.clan {
        inherit self;
        imports = [ ./clan.nix ];
        specialArgs = { inherit inputs; };
      };
      systems = [
        "x86_64-linux"
        "aarch64-linux"
        "aarch64-darwin"
        "x86_64-darwin"
      ];
    in
    {
      inherit (clan.config) nixosConfigurations nixosModules clanInternals;
      clan = clan.config;

      # `nix develop` gives you both CLIs: cclan plans, clan deploys.
      devShells = nixpkgs.lib.genAttrs systems (system: {
        default = nixpkgs.legacyPackages.${system}.mkShell {
          packages = [
            clan-core.packages.${system}.clan-cli
            cclan.packages.${system}.cclan
          ];
        };
      });
    };
}
