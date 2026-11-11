# pol from a source checkout (a flake input of the federation).
#
# The layout follows what scripts/node/setup.sh puts on a node, minus the
# home directory: serve.py with server/ next to it (serve.py imports the
# package from its own directory), the Vite build of the pages as site/,
# and scripts/node/ where the repository has it, because audit.py imports
# server/ from two directories up. Nothing here is writable; the node's
# state lives in hub-data, outside the store.
#
# npm dependencies are fetched from package-lock.json by fetchNpmDeps,
# platform packages included (rollup and esbuild need their linux binaries;
# importNpmLock leaves optional packages out). Their hash is
# `[sibian] npm_deps_hash` in cclan.toml: when pol changes its
# dependencies, the build fails and prints the new one.
{
  lib,
  stdenv,
  buildNpmPackage,
  python3,
  src,
  npmDepsHash ? lib.fakeHash,
}:
let
  # serve.py needs cryptography as soon as it keeps data (it verifies every
  # record it stores); the rest is the standard library.
  python = python3.withPackages (ps: [ ps.cryptography ]);

  # The iroh relay must speak the version wasm/near was built against.
  cargo = lib.splitString "\n" (builtins.readFile "${src}/wasm/near/Cargo.toml");
  irohLine = lib.findFirst (l: lib.hasPrefix "iroh = " l) null cargo;
  irohMatch = if irohLine == null then null else builtins.match ''.*version = "=?([0-9.]+)".*'' irohLine;
  irohVersion = if irohMatch == null then "1.3.0" else builtins.head irohMatch;
in
buildNpmPackage {
  pname = "pol";
  version = src.shortRev or src.dirtyShortRev or "unstable";
  inherit src;

  inherit npmDepsHash;

  # npm picks rollup's and esbuild's native binary by the libc it detects,
  # and detects it from the build machine (/usr/bin/ldd when there is one):
  # on a builder without a sandbox it can pick the musl binary for a glibc
  # node. The target's libc is known, so say it.
  npm_config_libc = if stdenv.hostPlatform.isMusl then "musl" else "glibc";

  # The lockfile pins every package but not the peer react that a nested
  # use-sync-external-store asks for; without this npm goes to the network
  # for it and fails offline (ENOTCACHED).
  npmFlags = [ "--legacy-peer-deps" ];

  # `npm run build` is `vite build`, into dist/.
  npmBuildScript = "build";

  installPhase = ''
    runHook preInstall
    share=$out/share/sibian
    mkdir -p $share
    cp serve.py $share/
    cp -r server $share/server
    rm -rf $share/server/__pycache__
    cp -r dist $share/site
    mkdir -p $share/scripts
    cp -r scripts/node $share/scripts/node
    runHook postInstall
  '';

  passthru = {
    inherit python irohVersion;
    share = "share/sibian";
  };

  meta = {
    description = "Sibian OS: the city server serve.py with its pages";
    platforms = lib.platforms.linux;
  };
}
