//go:build !js

package cli

import "embed"

// The page, the worker that runs cclan in the browser, and the WebAssembly
// build of cclan itself with Go's loader. The last two are made by
// `go generate ./internal/cli` and are not in git; without them the page
// runs every command on the server, as before.
//
//go:generate sh ./web/build.sh
//go:embed web
var webFiles embed.FS
