// Package elyby is the Ely.by skin provider.
package elyby

import (
	"context"
	"encoding/json"
	"net/url"
	"time"

	"github.com/overtheskins/overtheskins/internal/provider"
	"github.com/overtheskins/overtheskins/internal/provider/httpx"
	"github.com/overtheskins/overtheskins/internal/skin"
)

const baseURL = "http://skinsystem.ely.by/textures/"

func init() {
	provider.Register(&ElyBy{
		api: httpx.New("Ely.by", 10*time.Second, ""),
		tex: httpx.New("Ely.by textures", 15*time.Second, ""),
	})
}

type ElyBy struct{ api, tex *httpx.Client }

func (*ElyBy) Name() string { return "elyby" }
func (*ElyBy) ID() int      { return 2 }

func (e *ElyBy) Fetch(ctx context.Context, player string) (*skin.Skin, error) {
	b, err := e.api.GetBytes(ctx, baseURL+url.PathEscape(player), 1<<16)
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
	if len(b) == 0 || json.Unmarshal(b, &r) != nil || r.Skin.URL == "" {
		return nil, skin.ErrNotFound
	}
	return e.tex.Texture(ctx, r.Skin.URL, r.Skin.Metadata.Model == "slim")
}
