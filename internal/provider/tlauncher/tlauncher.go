// Package tlauncher is the TLauncher skin provider.
package tlauncher

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"
	"time"

	"github.com/overtheskins/overtheskins/internal/provider"
	"github.com/overtheskins/overtheskins/internal/provider/httpx"
	"github.com/overtheskins/overtheskins/internal/skin"
)

const profileURL = "https://auth.tlauncher.org/skin/profile/texture/login/"

func init() {
	provider.Register(&TLauncher{
		api: httpx.New("TLauncher", 10*time.Second, ""),
		tex: httpx.New("TLauncher textures", 15*time.Second, ""),
	})
}

type TLauncher struct{ api, tex *httpx.Client }

func (*TLauncher) Name() string { return "tlauncher" }
func (*TLauncher) ID() int      { return 3 }

func (t *TLauncher) Fetch(ctx context.Context, player string) (*skin.Skin, error) {
	b, err := t.api.GetBytes(ctx, profileURL+url.PathEscape(player), 1<<16)
	if err != nil {
		return nil, err
	}
	var r struct {
		Skin struct {
			URL      string `json:"url"`
			Metadata struct {
				Model string `json:"model"`
			} `json:"metadata"`
		} `json:"SKIN"`
	}
	// Unknown names may be answered with a non-JSON page.
	if json.Unmarshal(b, &r) != nil || !strings.HasPrefix(r.Skin.URL, "http") {
		return nil, skin.ErrNotFound
	}
	return t.tex.Texture(ctx, r.Skin.URL, r.Skin.Metadata.Model == "slim")
}
