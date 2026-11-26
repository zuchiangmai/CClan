{ lib, buildGoModule }:

buildGoModule (finalAttrs: {
  pname = "cclan";
  version = "0.3.0";

  src = lib.fileset.toSource {
    root = ../.;
    fileset = lib.fileset.unions [
      ../go.mod
      ../cmd
      ../internal
      ../examples
    ];
  };

  # cclan uses the Go standard library only.
  vendorHash = null;

  ldflags = [
    "-s"
    "-w"
    "-X github.com/zuchiangmai/cclan/internal/cli.Version=${finalAttrs.version}"
  ];

  meta = {
    description = "Declarative deployment for a federation of city-states, on top of clan";
    homepage = "https://github.com/zuchiangmai/cclan";
    license = lib.licenses.mit;
    mainProgram = "cclan";
  };
})
