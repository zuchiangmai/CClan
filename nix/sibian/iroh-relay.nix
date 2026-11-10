# The iroh relay serve.py forwards /relay to, from n0's static musl release.
# The digests are the ones scripts/node/install.sh pins for 1.3.0; another
# version needs its digests from the GitHub release page.
{
  lib,
  stdenvNoCC,
  fetchurl,
  version ? "1.3.0",
}:
let
  targets = {
    x86_64-linux = {
      triple = "x86_64-unknown-linux-musl";
      "1.3.0" = "677f4c62342a6ba8044459b5fd4302f2b1dcb8402542072e3a4ade5039bc0b9e";
    };
    aarch64-linux = {
      triple = "aarch64-unknown-linux-musl";
      "1.3.0" = "dc4b9d620642026966d498763ec8ba3a6eefde8d39994b2d63e3d15d7af770f8";
    };
  };
  system = stdenvNoCC.hostPlatform.system;
  t = targets.${system} or (throw "iroh-relay: no release for ${system}");
  sha256 =
    t.${version}
      or (throw "iroh-relay ${version}: add its sha256 digests to nix/sibian/iroh-relay.nix (wasm/near pins this version)");
in
stdenvNoCC.mkDerivation {
  pname = "iroh-relay";
  inherit version;
  src = fetchurl {
    url = "https://github.com/n0-computer/iroh/releases/download/v${version}/iroh-relay-v${version}-${t.triple}.tar.gz";
    inherit sha256;
  };
  sourceRoot = ".";
  installPhase = ''
    install -Dm755 "$(find . -type f -name iroh-relay | head -1)" $out/bin/iroh-relay
  '';
  meta = {
    description = "iroh relay server, the static release sibian-os pins";
    homepage = "https://github.com/n0-computer/iroh";
    license = with lib.licenses; [
      mit
      asl20
    ];
    mainProgram = "iroh-relay";
    platforms = builtins.attrNames targets;
  };
}
