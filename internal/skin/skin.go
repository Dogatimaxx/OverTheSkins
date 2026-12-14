// Package skin defines the skin value shared by providers and renderers.
package skin

import (
	"bytes"
	"errors"
	"image"
	"image/draw"
	"image/png"
	"strings"
	"sync"
)

var (
	// ErrNotFound means a provider has no skin for the player.
	ErrNotFound = errors.New("skin not found")
	// ErrUnavailable means a provider is rate limited or down (as opposed to "no such player").
	ErrUnavailable = errors.New("skin source unavailable")
)

const (
	MaxBytes     = 1024 * 1024
	MaxDimension = 512 // HD skins: 64x64 times up to 8
	MinWidth     = 64
	MinHeight    = 32
)

// Skin is a decoded skin texture plus the original PNG bytes.
type Skin struct {
	PNG    []byte
	Image  *image.NRGBA
	Slim   bool   // arm model reported by the source
	Source string // provider that answered; empty for the default skin

	// K is the HD factor: the texture is 64K wide (K=1 is a vanilla 64x64 or 64x32 skin).
	K int

	baseOnce sync.Once
	base     *Skin
}

// Decode validates PNG bytes as a plausible skin and decodes them.
func Decode(b []byte, slim bool) (*Skin, error) {
	if len(b) > MaxBytes {
		return nil, errors.New("texture too large")
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	if cfg.Width < MinWidth || cfg.Height < MinHeight || cfg.Width > MaxDimension || cfg.Height > MaxDimension {
		return nil, errors.New("texture has unexpected dimensions")
	}
	src, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	nrgba, ok := src.(*image.NRGBA)
	if !ok || src.Bounds().Min != (image.Point{}) {
		nrgba = image.NewNRGBA(image.Rect(0, 0, src.Bounds().Dx(), src.Bounds().Dy()))
		draw.Draw(nrgba, nrgba.Bounds(), src, src.Bounds().Min, draw.Src)
	}
	sk := &Skin{PNG: b, Image: nrgba, Slim: slim, K: 1}
	w, h := cfg.Width, cfg.Height
	if w%64 == 0 && (h == w || h*2 == w) {
		sk.K = w / 64
	}
	return sk, nil
}

// Base returns the skin on the vanilla 64-pixel grid, sampling the center of each
// HD pixel block. Pixel-art styles that work per pixel use it. For K=1 it is s itself.
func (s *Skin) Base() *Skin {
	if s.K <= 1 {
		return s
	}
	s.baseOnce.Do(func() {
		k, b := s.K, s.Image.Bounds()
		img := image.NewNRGBA(image.Rect(0, 0, b.Dx()/k, b.Dy()/k))
		for y := 0; y < img.Rect.Dy(); y++ {
			for x := 0; x < img.Rect.Dx(); x++ {
				img.SetNRGBA(x, y, s.Image.NRGBAAt(b.Min.X+x*k+k/2, b.Min.Y+y*k+k/2))
			}
		}
		s.base = &Skin{PNG: s.PNG, Image: img, Slim: s.Slim, Source: s.Source, K: 1}
	})
	return s.base
}

// Legacy reports whether the skin is the old 64x32 layout.
func (s *Skin) Legacy() bool { b := s.Image.Bounds(); return b.Dy()*2 <= b.Dx() }

// LooksSlim infers the slim model from empty arm columns of a 64x64 texture.
func (s *Skin) LooksSlim() bool {
	s = s.Base()
	b := s.Image.Bounds()
	if b.Dx() != 64 || b.Dy() != 64 {
		return false
	}
	return s.transparent(54, 20, 2, 12) && s.transparent(46, 52, 2, 12)
}

func (s *Skin) transparent(x, y, w, h int) bool {
	for yy := y; yy < y+h; yy++ {
		for xx := x; xx < x+w; xx++ {
			if s.Image.NRGBAAt(xx, yy).A != 0 {
				return false
			}
		}
	}
	return true
}

// HatFullyOpaque detects the legacy artifact of an unused hat layer filled with opaque pixels.
func (s *Skin) HatFullyOpaque() bool {
	s = s.Base()
	b := s.Image.Bounds()
	for y := 8; y < 16; y++ {
		for x := 40; x < 48; x++ {
			if x >= b.Dx() || y >= b.Dy() || s.Image.NRGBAAt(x, y).A != 255 {
				return false
			}
		}
	}
	return true
}

// ParseModel parses "slim"/"alex" and "classic"/"default"/"steve"; nil means auto.
func ParseModel(m string) *bool {
	t, f := true, false
	switch strings.ToLower(strings.TrimSpace(m)) {
	case "slim", "alex":
		return &t
	case "classic", "default", "steve":
		return &f
	}
	return nil
}

// ValidCape reports whether b is a plausible cape texture: a PNG at least 22x17
// and no larger than MaxDimension.
func ValidCape(b []byte) bool {
	if len(b) > MaxBytes {
		return false
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return false
	}
	return cfg.Width >= 22 && cfg.Height >= 17 && cfg.Width <= MaxDimension && cfg.Height <= MaxDimension
}
