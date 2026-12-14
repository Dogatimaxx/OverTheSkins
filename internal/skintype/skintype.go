// Package skintype defines pluggable skin types and their registry.
//
// A type is either a Renderer (produces a PNG, sized and framed by the API layer)
// or a Page (writes its own response). To add one, implement the interface, call
// Register in init(), and add a blank import to skintype/all.
package skintype

import (
	"fmt"
	"image"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/overtheskins/overtheskins/internal/skin"
)

// RenderFunc draws one image. slim is already resolved (?model, source metadata, pixel detection).
type RenderFunc func(s *skin.Skin, slim bool, size int) *image.NRGBA

// Renderer is an image skin type served at /{name}/{player}[/{size}][.png].
type Renderer interface {
	Name() string
	DefaultSize() int
	// Prepare validates query parameters before any lookup happens; an error answers 400.
	Prepare(p Params) (RenderFunc, error)
}

// Smooth marks renderers whose output is smooth (3D): zooming re-renders bigger
// instead of stretching, and the canvas is at least 64px.
type Smooth interface{ Smooth() bool }

// Page is a non-image skin type (raw texture, download, viewer).
type Page interface {
	Name() string
	NeedsSkin() bool
	Serve(w http.ResponseWriter, r *http.Request, player string, s *skin.Skin)
}

var (
	mu       sync.RWMutex
	registry = map[string]any{}
)

// Register adds a Renderer or Page.
func Register(t interface{ Name() string }) {
	switch t.(type) {
	case Renderer, Page:
	default:
		panic("skintype: must implement Renderer or Page")
	}
	mu.Lock()
	registry[t.Name()] = t
	mu.Unlock()
}

// Get returns a registered type by name.
func Get(name string) (any, bool) {
	mu.RLock()
	defer mu.RUnlock()
	t, ok := registry[name]
	return t, ok
}

// Names lists registered type names, sorted.
func Names() []string {
	mu.RLock()
	defer mu.RUnlock()
	out := make([]string, 0, len(registry))
	for n := range registry {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// Params wraps query parameters with validating accessors.
type Params struct{ Q url.Values }

// Error is a client mistake; the API answers it with 400.
type Error string

func (e Error) Error() string { return string(e) }

func (p Params) Get(name string) string { return p.Q.Get(name) }

func ParseFlag(raw string, def bool) bool {
	switch strings.ToLower(raw) {
	case "":
		return def
	case "0", "false", "off", "no", "none":
		return false
	}
	return true
}

func (p Params) Flag(name string, def bool) bool { return ParseFlag(p.Q.Get(name), def) }

// Angle reads an optional degree value in [min, max].
func (p Params) Angle(name string, min, max float64) (*float64, error) {
	raw := p.Q.Get(name)
	if raw == "" {
		return nil, nil
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil || v != v || v < min || v > max {
		return nil, Error(fmt.Sprintf("Invalid %s. Use a number of degrees from %g to %g.", name, min, max))
	}
	return &v, nil
}

// ViewMirror reads ?view=front|back and ?mirror=left|right.
func (p Params) ViewMirror() (back, mirrorLeft bool, err error) {
	switch strings.ToLower(p.Q.Get("view")) {
	case "", "front":
	case "back":
		back = true
	default:
		return false, false, Error("Invalid view. Use front or back.")
	}
	switch strings.ToLower(p.Q.Get("mirror")) {
	case "", "right":
	case "left":
		mirrorLeft = true
	default:
		return false, false, Error("Invalid mirror. Use left or right.")
	}
	return back, mirrorLeft, nil
}

// Layers selects which second-layer parts are drawn and the antialiasing level.
type Layers struct {
	Hat, Jacket, LeftSleeve, RightSleeve, LeftPants, RightPants bool
	AA                                                          int
}

// Layers reads hat, jacket, sleeves, pants, lsleeve, rsleeve, lpants, rpants and aa/antialias.
func (p Params) Layers() (Layers, error) {
	sleeves, pants := p.Flag("sleeves", true), p.Flag("pants", true)
	l := Layers{
		Hat: p.Flag("hat", true), Jacket: p.Flag("jacket", true),
		LeftSleeve: p.Flag("lsleeve", sleeves), RightSleeve: p.Flag("rsleeve", sleeves),
		LeftPants: p.Flag("lpants", pants), RightPants: p.Flag("rpants", pants),
		AA: 3,
	}
	raw := p.Q.Get("aa")
	if raw == "" {
		raw = p.Q.Get("antialias")
	}
	switch strings.ToLower(raw) {
	case "":
	case "off", "false", "no", "none", "0":
		l.AA = 1
	case "on", "true", "yes":
		l.AA = 3
	default:
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 4 {
			return l, Error("Invalid aa. Use off, on, or a level from 1 to 4.")
		}
		l.AA = n
	}
	return l, nil
}
