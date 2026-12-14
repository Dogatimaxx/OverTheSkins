// Package assets embeds files shipped with the binary.
package assets

import _ "embed"

// Steve is the bundled default skin, so the fallback never depends on the network.
//
//go:embed steve.png
var Steve []byte
