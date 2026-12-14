// Package styled holds flat pixel-art styles: mini (chibi) and drops.
package styled

import (
	"image"
	"image/color"
	"math"

	"github.com/overtheskins/overtheskins/internal/imgutil"
	"github.com/overtheskins/overtheskins/internal/skin"
	"github.com/overtheskins/overtheskins/internal/skintype"
)

func init() {
	skintype.Register(mini{})
	skintype.Register(drops{})
}

// ---- shared 16x32 composition ----

func compose(s *skin.Skin, slim, back bool, o skintype.Layers) *image.NRGBA {
	s = s.Base()
	c := imgutil.New(16, 32)
	b := s.Image.Bounds()
	legacy := s.Legacy()
	aw := 4
	if slim {
		aw = 3
	}
	draw := func(sx, sy, w, h, dx, dy int, flip bool) {
		if sx+w > b.Dx() || sy+h > b.Dy() {
			return
		}
		p := imgutil.Crop(s.Image, sx, sy, w, h)
		if flip {
			p = imgutil.FlipH(p)
		}
		imgutil.Over(c, p, dx, dy)
	}
	off := 0
	if slim {
		off = 1
	}

	if !back {
		draw(8, 8, 8, 8, 4, 0, false)
		if o.Hat && !s.HatFullyOpaque() {
			draw(40, 8, 8, 8, 4, 0, false)
		}
		draw(20, 20, 8, 12, 4, 8, false)
		if !legacy && o.Jacket {
			draw(20, 36, 8, 12, 4, 8, false)
		}
		draw(44, 20, aw, 12, off, 8, false)
		if !legacy && o.RightSleeve {
			draw(44, 36, aw, 12, off, 8, false)
		}
		if legacy {
			draw(44, 20, aw, 12, 12, 8, true)
		} else {
			draw(36, 52, aw, 12, 12, 8, false)
			if o.LeftSleeve {
				draw(52, 52, aw, 12, 12, 8, false)
			}
		}
		draw(4, 20, 4, 12, 4, 20, false)
		if !legacy && o.RightPants {
			draw(4, 36, 4, 12, 4, 20, false)
		}
		if legacy {
			draw(4, 20, 4, 12, 8, 20, true)
		} else {
			draw(20, 52, 4, 12, 8, 20, false)
			if o.LeftPants {
				draw(4, 52, 4, 12, 8, 20, false)
			}
		}
		return c
	}

	draw(24, 8, 8, 8, 4, 0, false)
	if o.Hat {
		draw(56, 8, 8, 8, 4, 0, false)
	}
	draw(32, 20, 8, 12, 4, 8, false)
	if !legacy && o.Jacket {
		draw(32, 36, 8, 12, 4, 8, false)
	}
	rightArmX := 40 + 8 + aw
	if legacy {
		draw(rightArmX, 20, aw, 12, off, 8, true)
	} else {
		draw(32+8+aw, 52, aw, 12, off, 8, false)
		if o.LeftSleeve {
			draw(48+8+aw, 52, aw, 12, off, 8, false)
		}
	}
	draw(rightArmX, 20, aw, 12, 12, 8, false)
	if !legacy && o.RightSleeve {
		draw(rightArmX, 36, aw, 12, 12, 8, false)
	}
	if legacy {
		draw(12, 20, 4, 12, 4, 20, true)
	} else {
		draw(28, 52, 4, 12, 4, 20, false)
		if o.LeftPants {
			draw(12, 52, 4, 12, 4, 20, false)
		}
	}
	draw(12, 20, 4, 12, 8, 20, false)
	if !legacy && o.RightPants {
		draw(12, 36, 4, 12, 8, 20, false)
	}
	return c
}

// prepare reads the options common to mini and drops. invertMirror flips unless mirror=left.
func prepare(p skintype.Params) (back, flip bool, o skintype.Layers, err error) {
	var mirrorLeft bool
	if back, mirrorLeft, err = p.ViewMirror(); err != nil {
		return
	}
	if o, err = p.Layers(); err != nil {
		return
	}
	return back, mirrorLeft, o, nil
}

// ---- mini: full-size head on a half-size body ----

type mini struct{}

func (mini) Name() string     { return "mini" }
func (mini) DefaultSize() int { return 128 }
func (mini) Prepare(p skintype.Params) (skintype.RenderFunc, error) {
	back, mirror, o, err := prepare(p)
	if err != nil {
		return nil, err
	}
	return func(s *skin.Skin, slim bool, size int) *image.NRGBA {
		full := compose(s, slim, back, o)
		c := imgutil.New(10, 20)
		put := func(x, y, w, h, tw, th, dx, dy int) {
			imgutil.Over(c, imgutil.Box(imgutil.Crop(full, x, y, w, h), tw, th), dx, dy)
		}
		aw, off := 4, 0
		if slim {
			aw, off = 3, 1
		}
		put(4, 0, 8, 8, 8, 8, 1, 1)
		put(4, 8, 8, 12, 4, 6, 3, 9)
		put(off, 8, aw, 12, 2, 6, 1, 9)
		put(12, 8, aw, 12, 2, 6, 7, 9)
		put(4, 20, 4, 12, 2, 4, 3, 15)
		put(8, 20, 4, 12, 2, 4, 5, 15)
		out := imgutil.Square(c, size)
		if mirror {
			out = imgutil.FlipH(out)
		}
		return out
	}, nil
}

// ---- drops ----
// Port of the mc-tools.net avatar maker algorithm.

const (
	dropsW      = 28
	dropsH      = 32
	dropsFigure = 0.88
)

type drops struct{}

func (drops) Name() string     { return "drops" }
func (drops) DefaultSize() int { return 128 }
func (drops) Prepare(p skintype.Params) (skintype.RenderFunc, error) {
	back, mirrorLeft, o, err := prepare(p)
	if err != nil {
		return nil, err
	}
	return func(s *skin.Skin, slim bool, size int) *image.NRGBA {
		out := renderDrops(s, size, slim, o, back)
		// Drops is drawn facing the other way, so its flip is inverted.
		if !mirrorLeft {
			out = imgutil.FlipH(out)
		}
		return out
	}, nil
}

func shade(c color.NRGBA, f float64) color.NRGBA {
	if f == 1 {
		return c
	}
	r := func(v uint8) uint8 { return uint8(math.Round(float64(v) * f)) }
	return color.NRGBA{r(c.R), r(c.G), r(c.B), c.A}
}

func renderDrops(s *skin.Skin, size int, slim bool, opt skintype.Layers, back bool) *image.NRGBA {
	s = s.Base()
	legacy := s.Legacy()
	g := make([]color.NRGBA, dropsW*dropsH)
	px := func(x, y int) color.NRGBA { return s.Image.NRGBAAt(x, y) }
	set := func(x, y int, c color.NRGBA) {
		if x >= 0 && y >= 0 && x < dropsW && y < dropsH {
			g[y*dropsW+x] = c
		}
	}
	get := func(x, y int) color.NRGBA { return g[y*dropsW+x] }

	fill := func(c0, r0, c1, r1, sx0, sy0, sx1, sy1 int, factor float64, flip, overlay bool) {
		dw, dh, sw, sh := c1-c0, r1-r0, sx1-sx0, sy1-sy0
		for dy := 0; dy < dh; dy++ {
			for dx := 0; dx < dw; dx++ {
				sd := dx
				if flip {
					sd = dw - 1 - dx
				}
				p := px(sx0+sd*sw/dw, sy0+dy*sh/dh)
				if overlay && p.A == 0 {
					continue
				}
				set(c0+dx, r0+dy, shade(p, factor))
			}
		}
	}
	fillFace := func(c0, r0, c1, r1, sx0, sy0, sy1 int, overlay bool) {
		widths := [8]int{2, 2, 2, 1, 1, 2, 2, 2}
		dh, sh, dx := r1-r0, sy1-sy0, 0
		for i := 0; i < 8; i++ {
			for dy := 0; dy < dh; dy++ {
				p := px(sx0+i, sy0+dy*sh/dh)
				if overlay && p.A == 0 {
					continue
				}
				for k := 0; k < widths[i]; k++ {
					set(c0+dx+k, r0+dy, p)
				}
			}
			dx += widths[i]
		}
	}
	edge := func(c0, r0, c1, r1 int) {
		const f = 0.7
		for x := c0; x < c1; x++ {
			set(x, r0, shade(get(x, r0), f))
			set(x, r1-1, shade(get(x, r1-1), f))
		}
		for y := r0 + 1; y < r1-1; y++ {
			set(c0, y, shade(get(c0, y), f))
			set(c1-1, y, shade(get(c1-1, y), f))
		}
	}

	aw := 4
	if slim {
		aw = 3
	}
	pick := func(cond bool, a, b int) int {
		if cond {
			return a
		}
		return b
	}
	fw := pick(back, aw, 4)
	rArmX := pick(back, 40+8+aw, 44)
	lArmX := pick(back, 32+8+aw, 36)
	lSleeveX := pick(back, 48+8+aw, 52)
	rLegX := pick(back, 12, 4)
	lLegX := pick(back, 28, 20)
	lPantsX := pick(back, 12, 4)
	torsoX := pick(back, 32, 20)
	faceX := pick(back, 24, 8)
	hatFaceX := pick(back, 56, 40)
	sideX := pick(back, 0, 16)
	hatSideX := pick(back, 32, 48)

	limb := func(c0, c1, r0, rMain, rEnd, sx, sw, sy int, flip, overlay bool) {
		const h = 12
		fill(c0, r0, c1, rMain, sx, sy, sx+sw, sy+h-1, 1, flip, overlay)
		fill(c0, rMain, c1, rEnd, sx, sy+h-1, sx+sw, sy+h, 1, flip, overlay)
	}

	// Base layer
	fillFace(2, 5, 16, 21, faceX, 8, 16, false)
	fill(16, 5, 24, 21, sideX, 8, sideX+8, 16, 0.78, false, false)
	fill(6, 21, 17, 25, torsoX, 20, torsoX+8, 32, 1, false, false)
	if !back {
		limb(3, 6, 21, 25, 26, rArmX, fw, 20, false, false)
		if legacy {
			limb(17, 24, 21, 25, 26, rArmX, fw, 20, true, false)
		} else {
			limb(17, 24, 21, 25, 26, lArmX, fw, 52, false, false)
		}
	} else {
		if legacy {
			limb(3, 6, 21, 25, 26, rArmX, fw, 20, true, false)
		} else {
			limb(3, 6, 21, 25, 26, lArmX, fw, 52, false, false)
		}
		limb(17, 24, 21, 25, 26, rArmX, fw, 20, false, false)
	}
	for cy := 21; cy < 26; cy++ {
		for cx := 21; cx < 24; cx++ {
			set(cx, cy, shade(get(cx, cy), 0.88))
		}
	}

	if !back {
		limb(6, 12, 25, 27, 28, rLegX, 4, 20, false, false)
		if legacy {
			limb(12, 17, 25, 27, 28, rLegX, 4, 20, true, false)
		} else {
			limb(12, 17, 25, 27, 28, lLegX, 4, 52, false, false)
		}
	} else {
		if legacy {
			limb(6, 12, 25, 27, 28, rLegX, 4, 20, true, false)
		} else {
			limb(6, 12, 25, 27, 28, lLegX, 4, 52, false, false)
		}
		limb(12, 17, 25, 27, 28, rLegX, 4, 20, false, false)
	}
	fill(17, 26, 19, 27, rLegX, 20, rLegX+4, 31, 0.82, false, false)
	fill(17, 27, 19, 28, rLegX, 31, rLegX+4, 32, 0.82, false, false)

	edge(2, 5, 16, 21)
	edge(16, 5, 24, 21)
	edge(3, 21, 6, 26)
	edge(17, 21, 24, 26)
	edge(6, 25, 12, 28)
	edge(12, 25, 17, 28)

	// Second layers
	if opt.Hat && !s.HatFullyOpaque() {
		fillFace(2, 5, 16, 21, hatFaceX, 8, 16, true)
		fill(17, 5, 25, 21, hatSideX, 8, hatSideX+8, 16, 0.78, false, true)
	}
	if opt.Jacket {
		fill(6, 21, 17, 25, torsoX, 36, torsoX+8, 48, 1, false, true)
	}
	rSleeve := func(c0, c1 int) {
		if opt.RightSleeve {
			limb(c0, c1, 21, 25, 26, rArmX, fw, 36, false, true)
		}
	}
	lSleeve := func(c0, c1 int) {
		if !opt.LeftSleeve {
			return
		}
		if legacy {
			limb(c0, c1, 21, 25, 26, rArmX, fw, 36, true, true)
		} else {
			limb(c0, c1, 21, 25, 26, lSleeveX, fw, 52, false, true)
		}
	}
	rPants := func(c0, c1 int) {
		if opt.RightPants {
			limb(c0, c1, 25, 27, 28, rLegX, 4, 36, false, true)
		}
	}
	lPants := func(c0, c1 int) {
		if !opt.LeftPants {
			return
		}
		if legacy {
			limb(c0, c1, 25, 27, 28, rLegX, 4, 36, true, true)
		} else {
			limb(c0, c1, 25, 27, 28, lPantsX, 4, 52, false, true)
		}
	}
	if !back {
		rSleeve(3, 6)
		lSleeve(17, 24)
		rPants(6, 12)
		lPants(12, 17)
	} else {
		lSleeve(3, 6)
		rSleeve(17, 24)
		lPants(6, 12)
		rPants(12, 17)
	}
	if opt.RightPants {
		fill(17, 26, 19, 27, rLegX, 36, rLegX+4, 47, 0.82, false, true)
		fill(17, 27, 19, 28, rLegX, 47, rLegX+4, 48, 0.82, false, true)
	}

	scale := float64(size) * dropsFigure / dropsH
	startX, startY := (float64(size)-dropsW*scale)/2, (float64(size)-dropsH*scale)/2
	img := imgutil.New(size, size)
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			gx := int(math.Floor((float64(x) + 0.5 - startX) / scale))
			gy := int(math.Floor((float64(y) + 0.5 - startY) / scale))
			if gx >= 0 && gy >= 0 && gx < dropsW && gy < dropsH {
				img.SetNRGBA(x, y, g[gy*dropsW+gx])
			}
		}
	}
	return img
}
