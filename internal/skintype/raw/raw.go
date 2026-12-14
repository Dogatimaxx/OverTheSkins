// Package raw serves the unmodified skin texture: /skin/{player} and /download/{player}.
package raw

import (
	"mime"
	"net/http"

	"github.com/overtheskins/overtheskins/internal/skin"
	"github.com/overtheskins/overtheskins/internal/skintype"
)

func init() {
	skintype.Register(page{"skin", false})
	skintype.Register(page{"download", true})
}

type page struct {
	name     string
	download bool
}

func (p page) Name() string    { return p.name }
func (p page) NeedsSkin() bool { return true }

func (p page) Serve(w http.ResponseWriter, _ *http.Request, player string, s *skin.Skin) {
	h := w.Header()
	h.Set("Content-Type", "image/png")
	if p.download {
		h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": player + ".png"}))
	} else {
		// Lets clients such as the 3D viewer pick the right arm width instead of guessing from pixels.
		model := "classic"
		if s.Slim {
			model = "slim"
		}
		h.Set("X-Skin-Model", model)
	}
	w.Write(s.PNG)
}
