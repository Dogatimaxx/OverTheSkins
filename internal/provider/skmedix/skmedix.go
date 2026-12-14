// Package skmedix is the SKMedix skin provider.
package skmedix

import (
	"context"
	"crypto/md5"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"time"

	"github.com/overtheskins/overtheskins/internal/provider"
	"github.com/overtheskins/overtheskins/internal/provider/httpx"
	"github.com/overtheskins/overtheskins/internal/skin"
)

const (
	profileURL  = "https://sessionserver.skmedix.pl/profile/secure/"
	textureHost = "textures.skmedix.pl"
)

func init() {
	provider.Register(&SKMedix{
		api: httpx.New("SKMedix", 15*time.Second, "sklauncher/3.2"),
		tex: httpx.New("SKMedix textures", 15*time.Second, ""),
	})
}

type SKMedix struct{ api, tex *httpx.Client }

func (*SKMedix) Name() string { return "skmedix" }
func (*SKMedix) ID() int      { return 4 }

// offlineUUID is Java's UUID.nameUUIDFromBytes("OfflinePlayer:" + name), without dashes.
func offlineUUID(name string) string {
	sum := md5.Sum([]byte("OfflinePlayer:" + name))
	sum[6] = sum[6]&0x0f | 0x30
	sum[8] = sum[8]&0x3f | 0x80
	return hex.EncodeToString(sum[:])
}

func (s *SKMedix) Fetch(ctx context.Context, player string) (*skin.Skin, error) {
	return s.FetchUUID(ctx, offlineUUID(player))
}

// FetchUUID reads a SKMedix profile by UUID (32 hex digits).
func (s *SKMedix) FetchUUID(ctx context.Context, id string) (*skin.Skin, error) {
	b, err := s.api.GetBytes(ctx, profileURL+id+".json", 1<<16)
	if err != nil {
		return nil, err
	}
	var prof struct {
		Properties []struct{ Value string } `json:"properties"`
	}
	if json.Unmarshal(b, &prof) != nil || len(prof.Properties) == 0 || prof.Properties[0].Value == "" {
		return nil, skin.ErrNotFound
	}
	raw, err := base64.StdEncoding.DecodeString(prof.Properties[0].Value)
	if err != nil {
		return nil, skin.ErrNotFound
	}
	var payload struct {
		Textures struct {
			Skin struct {
				URL      string `json:"url"`
				Metadata struct {
					Model string `json:"model"`
				} `json:"metadata"`
			} `json:"SKIN"`
		} `json:"textures"`
	}
	if json.Unmarshal(raw, &payload) != nil {
		return nil, skin.ErrNotFound
	}
	u, err := url.Parse(payload.Textures.Skin.URL)
	// Only accept SKMedix texture hosts.
	if err != nil || u.Host != textureHost {
		return nil, skin.ErrNotFound
	}
	return s.tex.Texture(ctx, u.String(), payload.Textures.Skin.Metadata.Model == "slim")
}
