// Package phoneglide embeds the browser UI so a built binary is self-contained.
package phoneglide

import "embed"

//go:embed web
var WebFS embed.FS
