package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/overtheskins/overtheskins/internal/config"
	_ "github.com/overtheskins/overtheskins/internal/provider/all"
	"github.com/overtheskins/overtheskins/internal/service"
	_ "github.com/overtheskins/overtheskins/internal/skintype/all"
)

func handler(t *testing.T, perMinute int) http.Handler {
	t.Helper()
	cfg := config.Config{Providers: []string{"mojang"}, RateLimitPerMinute: perMinute, RenderConcurrency: 1, RenderMaxQueue: 4}
	svc, err := service.New(cfg.Providers)
	if err != nil {
		t.Fatal(err)
	}
	return New(cfg, svc)
}

func get(h http.Handler, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
	return rec
}

func TestValidation(t *testing.T) {
	h := handler(t, 0)
	for path, want := range map[string]int{
		"/avatar/bad%20name":        400,
		"/avatar/Notch?size=4":      400,
		"/avatar/Notch?priority=11": 400,
		"/avatar/Notch?scale=9":     400,
		"/body/Notch?view=side":     400,
		"/isohead/Notch?yaw=999":    400,
		"/nope/Notch":               400,
		"/nope/a/b":                 404,
		"/health":                   200,
	} {
		if got := get(h, path).Code; got != want {
			t.Errorf("%s: got %d want %d", path, got, want)
		}
	}
}

func TestRateLimit(t *testing.T) {
	h := handler(t, 3)
	for i := 0; i < 3; i++ {
		get(h, "/nope/x")
	}
	if got := get(h, "/nope/x").Code; got != 429 {
		t.Fatalf("got %d want 429", got)
	}
	if got := get(h, "/health").Code; got != 200 {
		t.Fatalf("health limited: %d", got)
	}
}
