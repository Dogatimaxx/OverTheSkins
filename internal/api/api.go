// Package api is the HTTP layer. It only talks to the provider, skintype and service registries.
package api

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/overtheskins/overtheskins/internal/cache"
	"github.com/overtheskins/overtheskins/internal/config"
	"github.com/overtheskins/overtheskins/internal/imgutil"
	"github.com/overtheskins/overtheskins/internal/provider"
	"github.com/overtheskins/overtheskins/internal/ratelimit"
	"github.com/overtheskins/overtheskins/internal/service"
	"github.com/overtheskins/overtheskins/internal/site"
	"github.com/overtheskins/overtheskins/internal/skin"
	"github.com/overtheskins/overtheskins/internal/skintype"
)

var usernameRe = regexp.MustCompile(`^[\p{L}\p{N}\-_.!$%^&*()\[\]:;]+$`)

const (
	minSize, maxSize   = 8, 512
	minScale, maxScale = 0.1, 4.0
	maxOffset          = 2048
	priorityHelp       = "Invalid priority. Use distinct digits: 1 Mojang, 2 Ely.by, 3 TLauncher, 4 SKMedix, 5 Drasl, 6 Blessing Skin, 7 LittleSkin (e.g. ?priority=213)."
)

type rendered struct {
	png  []byte
	etag string
	src  *skin.Skin // the skin this image was drawn from; nil for fallback images
}

type Server struct {
	cfg     config.Config
	svc     *service.Service
	renders *cache.Cache[rendered]
	sched   *scheduler
}

func New(cfg config.Config, svc *service.Service) http.Handler {
	s := &Server{
		cfg: cfg, svc: svc,
		renders: cache.New(64<<20, func(r rendered) int64 { return int64(len(r.png)) }),
		sched:   newScheduler(cfg.RenderConcurrency, cfg.RenderMaxQueue),
	}
	m := http.NewServeMux()
	m.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		if site.WantsHTML(r) {
			site.ServeIndex(w, r)
			return
		}
		s.index(w, r)
	})
	m.HandleFunc("GET /styles.css", func(w http.ResponseWriter, r *http.Request) { site.Serve(w, r, "styles.css") })
	m.HandleFunc("GET /script.js", func(w http.ResponseWriter, r *http.Request) { site.Serve(w, r, "script.js") })
	m.HandleFunc("GET /skinview3d.bundle.js", func(w http.ResponseWriter, r *http.Request) { site.Serve(w, r, "skinview3d.bundle.js") })
	m.HandleFunc("GET /favicon.svg", func(w http.ResponseWriter, r *http.Request) { site.Serve(w, r, "favicon.svg") })
	m.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, r *http.Request) { site.Serve(w, r, "favicon.svg") })
	m.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, map[string]string{"status": "ok"})
	})
	m.HandleFunc("GET /providers", s.providersStatus)
	m.HandleFunc("GET /metrics", s.metricsText)
	m.HandleFunc("GET /{a}/{b}", s.dispatch)
	m.HandleFunc("GET /{a}/{b}/{c}", s.dispatch)
	return headers(accessLog(cfg.TrustProxy, limit(cfg, m)))
}

// headers adds CORS (so other sites and the playground can read status, size and ETag) and basic hardening.
func headers(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Access-Control-Allow-Origin", "*")
		h.Set("Access-Control-Expose-Headers", "X-Skin-Model, ETag, Retry-After")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		next.ServeHTTP(w, r)
	})
}

// unlimited paths are the site itself and the health check; only rendering is rate limited.
var unlimited = map[string]bool{"/": true, "/health": true, "/styles.css": true, "/script.js": true, "/favicon.svg": true, "/favicon.ico": true, "/skinview3d.bundle.js": true, "/providers": true, "/metrics": true}

func limit(cfg config.Config, next http.Handler) http.Handler {
	l := ratelimit.New(cfg.RateLimitPerMinute)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !unlimited[r.URL.Path] && !l.Allow(clientIP(cfg, r)) {
			w.Header().Set("Retry-After", "60")
			http.Error(w, "Too many requests.", http.StatusTooManyRequests)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func clientIP(cfg config.Config, r *http.Request) string {
	if cfg.TrustProxy {
		// The proxy appends the real client address, so the rightmost entry can't be spoofed.
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			parts := strings.Split(xff, ",")
			return strings.TrimSpace(parts[len(parts)-1])
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func (s *Server) index(w http.ResponseWriter, _ *http.Request) {
	var provs []map[string]any
	for _, p := range provider.All() {
		provs = append(provs, map[string]any{"name": p.Name(), "priority": p.ID()})
	}
	writeJSON(w, map[string]any{
		"name":      "OverTheSkins",
		"types":     skintype.Names(),
		"providers": provs,
		"usage":     "/{type}/{username}[/{size}][.png]; /{username}/{size} is shorthand for avatar; /cape/{username} and /capefront/{username}[/{size}] for capes; /providers; /metrics",
	})
}

// dispatch routes /{type}/{player}[/{size}] and the /{player}/{size} avatar shorthand.
func (s *Server) dispatch(w http.ResponseWriter, r *http.Request) {
	a, b, c := r.PathValue("a"), r.PathValue("b"), r.PathValue("c")
	switch a {
	case "cape":
		if c == "" {
			s.serveCape(w, r, strings.TrimSuffix(b, ".png"))
			return
		}
	case "capefront":
		s.serveCapeFront(w, r, b, c)
		return
	}
	if t, ok := skintype.Get(a); ok {
		s.serve(w, r, t, b, c)
		return
	}
	if c == "" {
		if t, ok := skintype.Get("avatar"); ok {
			s.serve(w, r, t, a, b)
			return
		}
	}
	http.NotFound(w, r)
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request, t any, player, sizeSeg string) {
	if utf8.RuneCountInString(player) > 36 || !usernameRe.MatchString(player) {
		http.Error(w, "Invalid username.", http.StatusBadRequest)
		return
	}
	priority := r.URL.Query().Get("priority")
	if _, ok := s.svc.Order(priority); !ok {
		http.Error(w, priorityHelp, http.StatusBadRequest)
		return
	}
	switch t := t.(type) {
	case skintype.Renderer:
		s.serveImage(w, r, t, player, sizeSeg, priority)
	case skintype.Page:
		s.servePage(w, r, t, player, priority)
	}
}

// resolve finds the skin. A player nobody knows gets the default skin (or 404 with ?default=404).
// When sources are only unavailable the default skin is served but marked degraded, and
// ?default=404 answers 503 instead of claiming the player doesn't exist.
func (s *Server) resolve(w http.ResponseWriter, r *http.Request, player, priority string) (sk *skin.Skin, degraded, ok bool) {
	res := s.svc.Lookup(r.Context(), player, priority)
	if res.Status == service.Found {
		return res.Skin, false, true
	}
	if r.URL.Query().Get("default") == "404" {
		if res.Status == service.Unavailable {
			w.Header().Set("Retry-After", "20")
			http.Error(w, "Skin sources are temporarily unavailable.", http.StatusServiceUnavailable)
		} else {
			http.Error(w, "Player not found.", http.StatusNotFound)
		}
		return nil, false, false
	}
	return s.svc.Default(), res.Status == service.Unavailable, true
}

func cacheControl(degraded bool) string {
	if degraded {
		return "public, max-age=20"
	}
	return "public, max-age=300, s-maxage=900, stale-while-revalidate=600"
}

func (s *Server) servePage(w http.ResponseWriter, r *http.Request, p skintype.Page, player, priority string) {
	var sk *skin.Skin
	if p.NeedsSkin() {
		var degraded, ok bool
		if sk, degraded, ok = s.resolve(w, r, player, priority); !ok {
			return
		}
		w.Header().Set("Cache-Control", cacheControl(degraded))
	}
	p.Serve(w, r, player, sk)
}

func badRequest(w http.ResponseWriter, msg string) { http.Error(w, msg, http.StatusBadRequest) }

func (s *Server) serveImage(w http.ResponseWriter, r *http.Request, rd skintype.Renderer, player, sizeSeg, priority string) {
	q := r.URL.Query()

	size := parseSize(q, sizeSeg, rd.DefaultSize())
	if size < minSize || size > maxSize {
		badRequest(w, "Size must be between 8 and 512.")
		return
	}

	scale, dx, dy, err := parseFrame(q.Get)
	if err != nil {
		badRequest(w, err.Error())
		return
	}
	render, err := rd.Prepare(skintype.Params{Q: q})
	if err != nil {
		badRequest(w, err.Error())
		return
	}

	key := strings.ToLower(r.URL.Path + "?" + r.URL.RawQuery)
	if img, ok := s.renders.Get(key); ok && s.renderCurrent(img, player, priority) {
		writeImage(w, r, img, false)
		return
	}

	sk, degraded, ok := s.resolve(w, r, player, priority)
	if !ok {
		return
	}

	data, err := s.sched.run(r.Context(), key, func() ([]byte, error) {
		return renderPNG(rd, render, sk, q.Get("model"), size, scale, dx, dy)
	})
	switch {
	case errors.Is(err, errBusy):
		w.Header().Set("Retry-After", "1")
		http.Error(w, "The server is busy rendering. Try again shortly.", http.StatusServiceUnavailable)
		return
	case err != nil:
		if r.Context().Err() == nil {
			http.Error(w, "Render failed.", http.StatusInternalServerError)
		}
		return
	}

	sum := sha256.Sum256(data)
	img := rendered{data, `"` + hex.EncodeToString(sum[:8]) + `"`, sk}
	// A fallback image drawn because the sources were down must not be remembered as the player's avatar.
	if !degraded {
		s.renders.Set(key, img, 5*time.Minute)
	}
	writeImage(w, r, img, degraded)
}

// renderCurrent reports whether a cached image still matches the skin the service holds,
// so a refreshed skin replaces its renders at once instead of when their own TTL ends.
func (s *Server) renderCurrent(img rendered, player, priority string) bool {
	cur, ok := s.svc.Peek(player, priority)
	if !ok || img.src == nil || cur == img.src {
		return true
	}
	return bytes.Equal(cur.PNG, img.src.PNG)
}

func writeImage(w http.ResponseWriter, r *http.Request, img rendered, degraded bool) {
	h := w.Header()
	h.Set("Content-Type", "image/png")
	h.Set("Cache-Control", cacheControl(degraded))
	h.Set("ETag", img.etag)
	if match := r.Header.Get("If-None-Match"); match != "" {
		for _, m := range strings.Split(match, ",") {
			if strings.TrimSpace(m) == img.etag || strings.TrimSpace(m) == "*" {
				w.WriteHeader(http.StatusNotModified)
				return
			}
		}
	}
	w.Write(img.png)
}

// parseFrame reads ?scale= (0.1 to 4) and ?x= / ?y= (whole pixels, -2048 to 2048).
func parseFrame(get func(string) string) (scale float64, dx, dy int, err error) {
	scale = 1
	if raw := get("scale"); raw != "" {
		v, perr := strconv.ParseFloat(raw, 64)
		if perr != nil || v != v || v < minScale || v > maxScale {
			return 0, 0, 0, fmt.Errorf("Invalid scale. Use a number from %g to %g.", minScale, maxScale)
		}
		scale = v
	}
	off := func(name string) (int, error) {
		raw := get(name)
		if raw == "" {
			return 0, nil
		}
		v, perr := strconv.Atoi(raw)
		if perr != nil || v < -maxOffset || v > maxOffset {
			return 0, fmt.Errorf("Invalid %s. Use a whole number of pixels from -%d to %d.", name, maxOffset, maxOffset)
		}
		return v, nil
	}
	if dx, err = off("x"); err != nil {
		return
	}
	dy, err = off("y")
	return
}

// parseSize reads the size from the path segment (/avatar/name/128.png) or ?size=; 0 when invalid.
func parseSize(q url.Values, sizeSeg string, def int) int {
	raw := q.Get("size")
	if sizeSeg != "" {
		raw = strings.TrimSuffix(sizeSeg, ".png")
	} else if raw == "" {
		return def
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return 0
	}
	return n
}

// renderPNG draws and frames one image and encodes it. ?model wins over the source's
// metadata, which wins over the texture itself.
func renderPNG(rd skintype.Renderer, render skintype.RenderFunc, sk *skin.Skin, model string, size int, scale float64, dx, dy int) ([]byte, error) {
	smooth := false
	if sm, ok := rd.(skintype.Smooth); ok {
		smooth = sm.Smooth()
	}
	slim := sk.Slim || sk.LooksSlim()
	if m := skin.ParseModel(model); m != nil {
		slim = *m
	}
	renderSize := size
	if smooth && scale > 1 {
		renderSize = int(min(2048, float64(size)*scale+0.999))
	}
	img := render(sk, slim, renderSize)
	cw, ch := img.Bounds().Dx(), img.Bounds().Dy()
	if smooth {
		cw, ch = max(size, 64), max(size, 64)
	}
	if scale != 1 || dx != 0 || dy != 0 || cw != img.Bounds().Dx() || ch != img.Bounds().Dy() {
		img = imgutil.Reframe(img, cw, ch, scale, dx, dy, smooth)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
