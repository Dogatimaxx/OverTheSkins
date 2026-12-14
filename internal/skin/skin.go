// Package skin defines the skin value shared by providers and renderers.
package skin

import (
	"bytes"
	"errors"
	"image"
	"image/draw"
	"image/png"
	"strings"
)

var (
	// ErrNotFound means a provider has no skin for the player.
	ErrNotFound = errors.New("skin not found")
	// ErrUnavailable means a provider is rate limited or down (as opposed to "no such player").
	ErrUnavailable = errors.New("skin source unavailable")
)

const (
	MaxBytes     = 512 * 1024
	MaxDimension = 1024
	MinWidth     = 64
	MinHeight    = 32
)

// Skin is a decoded skin texture plus the original PNG bytes.
type Skin struct {
	PNG    []byte
	Image  *image.NRGBA
	Slim   bool   // arm model reported by the source
	Source string // provider that answered; empty for the default skin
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
	nrgba := image.NewNRGBA(src.Bounds())
	draw.Draw(nrgba, nrgba.Bounds(), src, src.Bounds().Min, draw.Src)
	return &Skin{PNG: b, Image: nrgba, Slim: slim}, nil
}

// Legacy reports whether the skin is the old 64x32 layout.
func (s *Skin) Legacy() bool { return s.Image.Bounds().Dy() <= 32 }

// LooksSlim infers the slim model from empty arm columns of a 64x64 texture.
func (s *Skin) LooksSlim() bool {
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
