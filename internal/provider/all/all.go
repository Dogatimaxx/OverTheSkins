// Package all is the provider manifest: one blank import per provider.
package all

import (
	_ "github.com/overtheskins/overtheskins/internal/provider/elyby"
	_ "github.com/overtheskins/overtheskins/internal/provider/mojang"
	_ "github.com/overtheskins/overtheskins/internal/provider/skmedix"
	_ "github.com/overtheskins/overtheskins/internal/provider/tlauncher"
)
