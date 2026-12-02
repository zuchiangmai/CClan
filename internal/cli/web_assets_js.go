//go:build js

package cli

import "embed"

// In the browser, cclan does not serve itself.
var webFiles embed.FS
