// Package blessing is the shared client for Blessing Skin servers (Blessing Skin
// itself and LittleSkin, which runs it).
//
// It follows MCCustomSkinLoader's CustomSkinAPI: GET {root}/csl/{name}.json answers
// {"username", "skins": {"default"|"slim": hash}, "cape"} and the texture is
// {root}/csl/textures/{hash}. That is one request and tells the arm model. When the
// CSL answer has no skin (for example the name differs in case), the site's
// Yggdrasil API is tried. UUID and texture id lookups use Yggdrasil and the skin library.
package blessing

import (
	"bytes"
	"context"
	"encoding/json"
	"net/url"
	"strings"
	"time"

	"github.com/overtheskins/overtheskins/internal/provider/httpx"
	"github.com/overtheskins/overtheskins/internal/provider/yggdrasil"
	"github.com/overtheskins/overtheskins/internal/skin"
)

// Site talks to one Blessing Skin server.
type Site struct {
	root string // https://host, no trailing slash
	host string
	api  *httpx.Client
	tex  *httpx.Client
	ygg  *yggdrasil.Client
}

// New returns nil for an invalid root, which disables the provider.
func New(label, root string) *Site {
	root = strings.TrimRight(strings.TrimSpace(root), "/")
	u, err := url.Parse(root)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil
	}
	return &Site{
		root: root,
		host: u.Host,
		api:  httpx.New(label, 10*time.Second, ""),
		tex:  httpx.New(label+" textures", 15*time.Second, ""),
		ygg:  yggdrasil.New(label, root+"/api/yggdrasil"),
	}
}

// Fetch resolves a player name: CustomSkinAPI first, Yggdrasil as the fallback.
func (s *Site) Fetch(ctx context.Context, player string) (*skin.Skin, error) {
	if s == nil {
		return nil, skin.ErrNotFound
	}
	sk, err := s.fetchCSL(ctx, player)
	if err == nil || !isNotFound(err) {
		return sk, err
	}
	return s.ygg.Fetch(ctx, player)
}

func (s *Site) FetchUUID(ctx context.Context, id string) (*skin.Skin, error) {
	if s == nil {
		return nil, skin.ErrNotFound
	}
	return s.ygg.FetchUUID(ctx, id)
}

func (s *Site) FetchTextureID(ctx context.Context, tid string) (*skin.Skin, error) {
	if s == nil {
		return nil, skin.ErrNotFound
	}
	return s.ygg.FetchTextureID(ctx, tid)
}

// FetchCape reads the "cape" hash of the CustomSkinAPI answer, then the Yggdrasil profile.
func (s *Site) FetchCape(ctx context.Context, player string) ([]byte, error) {
	if s == nil {
		return nil, skin.ErrNotFound
	}
	b, err := s.api.GetBytes(ctx, s.root+"/csl/"+url.PathEscape(player)+".json", 1<<16)
	if err != nil && !isNotFound(err) {
		return nil, err
	}
	if err == nil {
		var r struct {
			Cape *string `json:"cape"`
		}
		if json.Unmarshal(b, &r) == nil && r.Cape != nil && isHex(*r.Cape) {
			return s.tex.Cape(ctx, s.root+"/csl/textures/"+*r.Cape)
		}
	}
	return s.ygg.FetchCape(ctx, player)
}

func isNotFound(err error) bool { return err == skin.ErrNotFound }

func (s *Site) fetchCSL(ctx context.Context, player string) (*skin.Skin, error) {
	b, err := s.api.GetBytes(ctx, s.root+"/csl/"+url.PathEscape(player)+".json", 1<<16)
	if err != nil {
		if strings.Contains(err.Error(), "too large") {
			return nil, skin.ErrNotFound
		}
		return nil, err
	}
	hash, slim := parseCSL(b)
	if hash == "" {
		return nil, skin.ErrNotFound
	}
	return s.tex.Texture(ctx, s.root+"/csl/textures/"+hash, slim)
}

// parseCSL picks the first non-empty skin entry in "skins" (CustomSkinLoader keeps
// the first skin model it meets) and falls back to the legacy "skin" field.
// Hashes must be hex so they cannot alter the texture path.
func parseCSL(b []byte) (hash string, slim bool) {
	var legacy struct {
		Skin string `json:"skin"`
	}
	_ = json.Unmarshal(b, &legacy)

	var top map[string]json.RawMessage
	if json.Unmarshal(b, &top) == nil {
		if raw, ok := top["skins"]; ok {
			dec := json.NewDecoder(bytes.NewReader(raw))
			if t, err := dec.Token(); err == nil && t == json.Delim('{') {
				for dec.More() {
					k, err := dec.Token()
					if err != nil {
						break
					}
					var v *string
					if dec.Decode(&v) != nil {
						break
					}
					model, _ := k.(string)
					if v == nil || !isHex(*v) {
						continue
					}
					switch strings.ToLower(model) {
					case "default", "slim":
						return *v, strings.ToLower(model) == "slim"
					}
				}
			}
		}
	}
	if isHex(legacy.Skin) {
		return legacy.Skin, false
	}
	return "", false
}

func isHex(s string) bool {
	if s == "" || len(s) > 128 {
		return false
	}
	for _, r := range s {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f' || r >= 'A' && r <= 'F') {
			return false
		}
	}
	return true
}
