//go:build !js

// Command cclan: declarative deployment for a federation of city-states,
// built on clan. See `cclan help`.
package main

import (
	"os"

	"github.com/zuchiangmai/cclan/internal/cli"
)

func main() {
	os.Exit(cli.Main(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
