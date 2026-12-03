#!/bin/sh
# Builds cclan for the browser: web/cclan.wasm.gz and Go's matching loader
# web/wasm_exec.js, which `cclan web` then embeds and serves. Run it through
# `go generate ./internal/cli`; set CCLAN_VERSION to stamp the version.
set -eu
cd "$(dirname "$0")"
out=$(mktemp -d)
trap 'rm -rf "$out"' EXIT
GOOS=js GOARCH=wasm go build -trimpath \
	-ldflags "-s -w -X github.com/zuchiangmai/cclan/internal/cli.Version=${CCLAN_VERSION:-dev}" \
	-o "$out/cclan.wasm" ../../../cmd/cclan
gzip -9n <"$out/cclan.wasm" >cclan.wasm.gz
root=$(go env GOROOT)
if [ -f "$root/lib/wasm/wasm_exec.js" ]; then
	cp "$root/lib/wasm/wasm_exec.js" wasm_exec.js
else
	cp "$root/misc/wasm/wasm_exec.js" wasm_exec.js
fi
chmod 644 wasm_exec.js cclan.wasm.gz
