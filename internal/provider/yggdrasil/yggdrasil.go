// Package yggdrasil is a shared client for Yggdrasil-style skin servers
// (authlib-injector API): Drasl, Blessing Skin, LittleSkin and similar.
package yggdrasil

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/overtheskins/overtheskins/internal/provider/httpx"
	"github.com/overtheskins/overtheskins/internal/skin"
)

// Client talks to one server. APIRoot is the authlib-injector API root,
// e.g. https://littleskin.cn/api/yggdrasil.
type Client struct {
	apiRoot string // no trailing slash
	origin  string // scheme://host of the server
	host    string // textures must come from this host
	api     *httpx.Client
	tex     *httpx.Client
}

// New returns nil when apiRoot is empty or invalid (provider disabled).
func New(label, apiRoot string) *Client {
	apiRoot = strings.TrimRight(strings.TrimSpace(apiRoot), "/")
	u, err := url.Parse(apiRoot)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil
	}
	return &Client{
		apiRoot: apiRoot,
		origin:  u.Scheme + "://" + u.Host,
		host:    u.Host,
		api:     httpx.New(label, 10*time.Second, ""),
		tex:     httpx.New(label+" textures", 15*time.Second, ""),
	}
}

func (c *Client) Fetch(ctx context.Context, player string) (*skin.Skin, error) {
	if c == nil {
		return nil, skin.ErrNotFound
	}
	id, err := c.profileID(ctx, player)
	if err != nil {
		return nil, err
	}
	return c.FetchUUID(ctx, id)
}

// FetchUUID reads the session profile of a UUID (32 hex digits).
func (c *Client) FetchUUID(ctx context.Context, id string) (*skin.Skin, error) {
	if c == nil {
		return nil, skin.ErrNotFound
	}
	b, err := c.api.GetBytes(ctx, c.apiRoot+"/sessionserver/session/minecraft/profile/"+url.PathEscape(id), 1<<16)
	if err != nil {
		return nil, err
	}
	var prof struct {
		Properties []struct{ Name, Value string } `json:"properties"`
	}
	if json.Unmarshal(b, &prof) != nil {
		return nil, skin.ErrNotFound
	}
	for _, p := range prof.Properties {
		if p.Name != "textures" {
			continue
		}
		raw, err := base64.StdEncoding.DecodeString(p.Value)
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
		// Only fetch textures hosted by the configured server.
		if err != nil || u.Host != c.host || (u.Scheme != "http" && u.Scheme != "https") {
			return nil, skin.ErrNotFound
		}
		return c.tex.Texture(ctx, u.String(), payload.Textures.Skin.Metadata.Model == "slim")
	}
	return nil, skin.ErrNotFound
}

// profileID resolves a name to a profile id via the bulk lookup endpoint.
func (c *Client) profileID(ctx context.Context, player string) (string, error) {
	body, _ := json.Marshal([]string{player})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.apiRoot+"/api/profiles/minecraft", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	b, err := c.api.Do(req, 1<<16)
	if err != nil {
		return "", err
	}
	var list []struct{ ID, Name string }
	if json.Unmarshal(b, &list) != nil {
		return "", skin.ErrNotFound
	}
	for _, e := range list {
		if strings.EqualFold(e.Name, player) && e.ID != "" {
			return e.ID, nil
		}
	}
	return "", skin.ErrNotFound
}

// FetchTextureID serves a skin library texture by id from the Blessing Skin
// endpoint /skinlib/info/{tid}. Capes and private textures are not found.
func (c *Client) FetchTextureID(ctx context.Context, tid string) (*skin.Skin, error) {
	if c == nil {
		return nil, skin.ErrNotFound
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.origin+"/skinlib/info/"+url.PathEscape(tid), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	b, err := c.api.Do(req, 1<<16)
	if err != nil {
		return nil, err
	}
	var info struct {
		Type   string          `json:"type"`
		Hash   string          `json:"hash"`
		Public json.RawMessage `json:"public"`
	}
	if json.Unmarshal(b, &info) != nil || info.Hash == "" {
		return nil, skin.ErrNotFound
	}
	if p := string(info.Public); p == "false" || p == "0" {
		return nil, skin.ErrNotFound
	}
	if info.Type != "steve" && info.Type != "alex" {
		return nil, skin.ErrNotFound
	}
	for _, r := range info.Hash {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f') {
			return nil, skin.ErrNotFound
		}
	}
	return c.tex.Texture(ctx, c.origin+"/textures/"+info.Hash, info.Type == "alex")
}
