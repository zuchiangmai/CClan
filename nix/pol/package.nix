# pol V0.3 from a source checkout (a flake input of the federation), built
# the way pol's deploy/zuchiangmai.com/deploy.sh builds a release: the
# workshop apps (`npm run build:market`), then the page with Vite for one
# did:zu directory (VITE_DIRECTORY), into site/. The host runs from the
# same tree, `node apps/cli/src/main.ts --profile host --patch <layer>`
# (Node strips the TypeScript types itself, from 22.18 on). Nothing here
# is writable; every city's data lives in its own state directory.
#
# npm dependencies come from package-lock.json through fetchNpmDeps. Their
# hash is `[pol] npm_deps_hash` in cclan.toml: when pol changes its
# dependencies, the build fails and prints the new one.
{
  lib,
  stdenv,
  buildNpmPackage,
  nodejs_22,
  nodejs_24,
  src,
  npmDepsHash ? lib.fakeHash,
  directory ? "https://plc.zuzalu.ink",
}:
let
  # pol's package.json asks for node >= 22.18.
  nodejs = if lib.versionAtLeast nodejs_22.version "22.18" then nodejs_22 else nodejs_24;
in
buildNpmPackage {
  pname = "pol";
  version = src.shortRev or src.dirtyShortRev or "unstable";
  inherit src npmDepsHash nodejs;

  # npm picks rollup's and esbuild's native binary by the libc it detects on
  # the build machine; the target's libc is known, so say it.
  npm_config_libc = if stdenv.hostPlatform.isMusl then "musl" else "glibc";

  # The page is built for one directory: it is where a browser resolves
  # every did:zu, so a federation with its own directory builds its own.
  env.VITE_DIRECTORY = directory;

  buildPhase = ''
    runHook preBuild
    npm run build:market
    npx vite build apps/web --outDir "$PWD/site" --emptyOutDir
    test -f site/index.html && test -f site/sw.js || { echo "the build has no page or no service worker" >&2; exit 1; }
    runHook postBuild
  '';

  # The whole tree: the host imports its packages from the workspace.
  installPhase = ''
    runHook preInstall
    mkdir -p $out/share
    cp -r . $out/share/pol
    runHook postInstall
  '';

  passthru = {
    inherit nodejs directory;
    share = "share/pol";
    irohVersion = "1.3.0";
  };

  meta = {
    description = "pol V0.3: the city host of the Zu protocol with its page";
    homepage = "https://github.com/zuchiangmai/pol";
    platforms = lib.platforms.linux;
  };
}
