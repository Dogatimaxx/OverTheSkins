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

type textures struct {
	Skin struct {
		URL      string `json:"url"`
		Metadata struct {
			Model string `json:"model"`
		} `json:"metadata"`
	} `json:"SKIN"`
	Cape struct {
		URL string `json:"url"`
	} `json:"CAPE"`
}

func (e *ElyBy) textures(ctx context.Context, player string) (*textures, error) {
	b, err := e.api.GetBytes(ctx, baseURL+url.PathEscape(player), 1<<16)
	if err != nil {
		return nil, err
	}
	var r textures
	if len(b) == 0 || json.Unmarshal(b, &r) != nil {
		return nil, skin.ErrNotFound
	}
	return &r, nil
}

func (e *ElyBy) Fetch(ctx context.Context, player string) (*skin.Skin, error) {
	r, err := e.textures(ctx, player)
	if err != nil {
		return nil, err
	}
	if r.Skin.URL == "" {
		return nil, skin.ErrNotFound
	}
	return e.tex.Texture(ctx, r.Skin.URL, r.Skin.Metadata.Model == "slim")
}

// FetchCape returns the player's Ely.by cape.
func (e *ElyBy) FetchCape(ctx context.Context, player string) ([]byte, error) {
	r, err := e.textures(ctx, player)
	if err != nil {
		return nil, err
	}
	if r.Cape.URL == "" {
		return nil, skin.ErrNotFound
	}
	return e.tex.Cape(ctx, r.Cape.URL)
}
