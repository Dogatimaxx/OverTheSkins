// Package all is the skin type manifest: one blank import per skin type package.
package all

import (
	_ "github.com/overtheskins/overtheskins/internal/skintype/flat"
	_ "github.com/overtheskins/overtheskins/internal/skintype/iso"
	_ "github.com/overtheskins/overtheskins/internal/skintype/raw"
	_ "github.com/overtheskins/overtheskins/internal/skintype/styled"
	_ "github.com/overtheskins/overtheskins/internal/skintype/viewer"
)
