// Package mojang is the Mojang skin provider (username -> UUID -> session profile -> texture).
package mojang

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/url"
	"strings"
	"time"

	"github.com/overtheskins/overtheskins/internal/provider"
	"github.com/overtheskins/overtheskins/internal/provider/httpx"
	"github.com/overtheskins/overtheskins/internal/skin"
)

const (
	lookupURL  = "https://api.mojang.com/users/profiles/minecraft/"
	profileURL = "https://sessionserver.mojang.com/session/minecraft/profile/"
)

func init() {
	provider.Register(&Mojang{
		api: httpx.New("Mojang", 10*time.Second, ""),
		tex: httpx.New("Mojang textures", 15*time.Second, ""),
	})
}

type Mojang struct{ api, tex *httpx.Client }

func (*Mojang) Name() string { return "mojang" }
func (*Mojang) ID() int      { return 1 }

type texture struct {
	URL      string `json:"url"`
	Metadata struct {
		Model string `json:"model"`
	} `json:"metadata"`
}

func (m *Mojang) Fetch(ctx context.Context, player string) (*skin.Skin, error) {
	var prof struct {
		ID string `json:"id"`
	}
	b, err := m.api.GetBytes(ctx, lookupURL+url.PathEscape(player), 1<<16)
	if err != nil {
		return nil, err
	}
	if json.Unmarshal(b, &prof) != nil || prof.ID == "" {
		return nil, skin.ErrNotFound
	}

	return m.FetchUUID(ctx, prof.ID)
}

// FetchUUID reads the session profile of a UUID (32 hex digits).
func (m *Mojang) FetchUUID(ctx context.Context, id string) (*skin.Skin, error) {
	b, err := m.api.GetBytes(ctx, profileURL+url.PathEscape(id), 1<<16)
	if err != nil {
		return nil, err
	}
	var sess struct {
		Properties []struct{ Name, Value string } `json:"properties"`
	}
	if json.Unmarshal(b, &sess) != nil {
		return nil, skin.ErrNotFound
	}
	for _, p := range sess.Properties {
		if !strings.EqualFold(p.Name, "textures") {
			continue
		}
		raw, err := base64.StdEncoding.DecodeString(p.Value)
		if err != nil {
			return nil, skin.ErrNotFound
		}
		var payload struct {
			Textures struct {
				Skin texture `json:"SKIN"`
			} `json:"textures"`
		}
		if json.Unmarshal(raw, &payload) != nil || payload.Textures.Skin.URL == "" {
			return nil, skin.ErrNotFound
		}
		t := payload.Textures.Skin
		return m.tex.Texture(ctx, t.URL, t.Metadata.Model == "slim")
	}
	return nil, skin.ErrNotFound
}
