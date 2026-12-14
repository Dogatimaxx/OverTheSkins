package api

import (
	"bytes"
	"context"
	"encoding/json"
	"image/png"
	"net/http"
	"strings"
	"testing"

	"github.com/overtheskins/overtheskins/internal/assets"
	"github.com/overtheskins/overtheskins/internal/config"
	"github.com/overtheskins/overtheskins/internal/provider"
	"github.com/overtheskins/overtheskins/internal/service"
	"github.com/overtheskins/overtheskins/internal/skin"
)

// capeProv has a cape (a 64x64 PNG is a valid cape size) for "caped" and none for anyone else.
type capeProv struct{}

func (capeProv) Name() string { return "apitest-cape" }
func (capeProv) ID() int      { return 81 }
func (capeProv) Fetch(context.Context, string) (*skin.Skin, error) {
	return nil, skin.ErrNotFound
}
func (capeProv) FetchCape(_ context.Context, p string) ([]byte, error) {
	if p == "caped" {
		return assets.Steve, nil
	}
	return nil, skin.ErrNotFound
}

func capeHandler(t *testing.T) http.Handler {
	t.Helper()
	provider.Register(capeProv{})
	cfg := config.Config{Providers: []string{"apitest-cape"}, RateLimitPerMinute: 0, RenderConcurrency: 1, RenderMaxQueue: 4}
	svc, err := service.New(cfg.Providers)
	if err != nil {
		t.Fatal(err)
	}
	return New(cfg, svc)
}

func TestCapeEndpoints(t *testing.T) {
	h := capeHandler(t)

	rec := get(h, "/cape/caped")
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "image/png" || !bytes.Equal(rec.Body.Bytes(), assets.Steve) {
		t.Fatalf("/cape/caped: %d %s", rec.Code, rec.Header().Get("Content-Type"))
	}
	if get(h, "/cape/caped.png").Code != 200 {
		t.Error(".png suffix should work")
	}
	if got := get(h, "/cape/nobody").Code; got != 404 {
		t.Errorf("no cape: %d", got)
	}
	if got := get(h, "/cape/bad%20name").Code; got != 400 {
		t.Errorf("bad name: %d", got)
	}

	rec = get(h, "/capefront/caped/160")
	if rec.Code != 200 {
		t.Fatalf("capefront: %d", rec.Code)
	}
	img, err := png.Decode(rec.Body)
	if err != nil || img.Bounds().Dy() != 160 || img.Bounds().Dx() != 100 {
		t.Fatalf("capefront should be 100x160, got %v %v", img.Bounds(), err)
	}
	if got := get(h, "/capefront/caped/4").Code; got != 400 {
		t.Errorf("size 4: %d", got)
	}
}

func TestProvidersAndMetrics(t *testing.T) {
	h := capeHandler(t)
	get(h, "/cape/caped") // makes the provider show up in the stats

	rec := get(h, "/providers")
	var out struct {
		Providers []struct {
			Name     string `json:"name"`
			Priority int    `json:"priority"`
			Cape     bool   `json:"cape"`
		} `json:"providers"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || len(out.Providers) < 7 {
		t.Fatalf("/providers: %v %s", err, rec.Body.String())
	}
	found := false
	for _, p := range out.Providers {
		if p.Name == "apitest-cape" && p.Priority == 81 && p.Cape {
			found = true
		}
	}
	if !found {
		t.Error("apitest-cape missing or without cape flag")
	}

	m := get(h, "/metrics")
	if m.Code != 200 || !strings.Contains(m.Body.String(), `overtheskins_provider_requests_total{provider="apitest-cape",result="found"}`) {
		t.Fatalf("/metrics: %d %s", m.Code, m.Body.String())
	}
}
