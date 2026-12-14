// Package flat holds the 2D pixel skin types: avatar, bust, body and pfp.
package flat

import (
	"image"

	"github.com/overtheskins/overtheskins/internal/imgutil"
	"github.com/overtheskins/overtheskins/internal/skin"
	"github.com/overtheskins/overtheskins/internal/skintype"
)

func init() {
	skintype.Register(avatar{})
	skintype.Register(bust{})
	skintype.Register(body{})
	skintype.Register(pfp{})
}

// part crops a region and draws its second layer (hx, hy) over it when that layer fits.
func part(s *skin.Skin, x, y, w, h, hx, hy int) *image.NRGBA {
	k := s.K
	p := imgutil.Crop(s.Image, x*k, y*k, w*k, h*k)
	b := s.Image.Bounds()
	if (hx+w)*k <= b.Dx() && (hy+h)*k <= b.Dy() {
		imgutil.Over(p, imgutil.Crop(s.Image, hx*k, hy*k, w*k, h*k), 0, 0)
	}
	return p
}

// on keeps an overlay coordinate when the layer is enabled, else moves it out of range so part skips it.
func on(enabled bool, x int) int {
	if enabled {
		return x
	}
	return 1 << 20
}

// hatX returns the head overlay x, or an out-of-range value to skip it when the
// overlay is a legacy opaque-black artifact that would black out the face.
func hatX(s *skin.Skin, x int) int {
	if s.HatFullyOpaque() {
		return 1 << 20
	}
	return x
}

// ---- avatar: 8x8 face plus hat ----

type avatar struct{}

func (avatar) Name() string     { return "avatar" }
func (avatar) DefaultSize() int { return 64 }
func (avatar) Prepare(skintype.Params) (skintype.RenderFunc, error) {
	return func(s *skin.Skin, _ bool, size int) *image.NRGBA {
		return imgutil.Nearest(part(s, 8, 8, 8, 8, hatX(s, 40), 8), size, size)
	}, nil
}

// ---- body: full front or back ----

type body struct{}

func (body) Name() string     { return "body" }
func (body) DefaultSize() int { return 100 }
func (body) Prepare(p skintype.Params) (skintype.RenderFunc, error) {
	back, mirror, err := p.ViewMirror()
	if err != nil {
		return nil, err
	}
	layers, err := p.Layers()
	if err != nil {
		return nil, err
	}
	return func(s *skin.Skin, slim bool, size int) *image.NRGBA {
		img := buildBody(s, size, !back, slim, layers)
		if mirror {
			img = imgutil.FlipH(img)
		}
		return img
	}, nil
}

func buildBody(s *skin.Skin, size int, front, slim bool, o skintype.Layers) *image.NRGBA {
	is64 := !s.Legacy()
	k := s.K
	c := imgutil.New(16*k, 32*k)
	put := func(dst *image.NRGBA, src image.Image, x, y int) { imgutil.Over(dst, src, x*k, y*k) }
	aw := 4
	if slim {
		aw = 3
	}
	pick := func(f, b int) int {
		if front {
			return f
		}
		return b
	}

	put(c, part(s, pick(8, 24), 8, 8, 8, on(o.Hat, hatX(s, pick(40, 56))), 8), 4, 0)
	put(c, part(s, pick(20, 32), 20, 8, 12, on(o.Jacket, pick(20, 32)), 36), 4, 8)

	armOff := 0
	if slim {
		armOff = 1
	}
	if front {
		right := part(s, 44, 20, aw, 12, on(o.RightSleeve, 44), 36)
		var left *image.NRGBA
		if is64 {
			left = part(s, 36, 52, aw, 12, on(o.LeftSleeve, 52), 52)
		} else {
			left = imgutil.FlipH(right)
		}
		put(c, right, armOff, 8)
		put(c, left, 12, 8)
	} else {
		rx, rhx := 52, 52
		lx, lhx := 44, 60
		if slim {
			rx, rhx, lx, lhx = 51, 51, 43, 59
		}
		rightBack := part(s, rx, 20, aw, 12, on(o.RightSleeve, rhx), 36)
		var leftBack *image.NRGBA
		if is64 {
			leftBack = part(s, lx, 52, aw, 12, on(o.LeftSleeve, lhx), 52)
		} else {
			leftBack = imgutil.FlipH(rightBack)
		}
		put(c, leftBack, armOff, 8)
		put(c, rightBack, 12, 8)
	}

	if front {
		rl := part(s, 4, 20, 4, 12, on(o.RightPants, 4), 36)
		var ll *image.NRGBA
		if is64 {
			ll = part(s, 20, 52, 4, 12, on(o.LeftPants, 4), 52)
		} else {
			ll = imgutil.FlipH(rl)
		}
		put(c, rl, 4, 20)
		put(c, ll, 8, 20)
	} else {
		rl := part(s, 12, 20, 4, 12, on(o.RightPants, 12), 36)
		var ll *image.NRGBA
		if is64 {
			ll = part(s, 28, 52, 4, 12, on(o.LeftPants, 12), 52)
		} else {
			ll = imgutil.FlipH(rl)
		}
		put(c, ll, 4, 20)
		put(c, rl, 8, 20)
	}
	return imgutil.Nearest(c, size/2, size)
}

// ---- bust: top half of the body ----

type bust struct{}

func (bust) Name() string     { return "bust" }
func (bust) DefaultSize() int { return 100 }
func (bust) Prepare(p skintype.Params) (skintype.RenderFunc, error) {
	back, mirror, err := p.ViewMirror()
	if err != nil {
		return nil, err
	}
	layers, err := p.Layers()
	if err != nil {
		return nil, err
	}
	return func(s *skin.Skin, slim bool, size int) *image.NRGBA {
		full := buildBody(s, 160, !back, slim, layers)
		top := imgutil.Crop(full, 0, 0, full.Bounds().Dx(), full.Bounds().Dy()/2)
		img := imgutil.Nearest(top, size, size)
		if mirror {
			img = imgutil.FlipH(img)
		}
		return img
	}, nil
}

// ---- pfp: stylized 20x20 pixel-art bust ----
// Ported from tinybrickboy/mcskin-api internal/render/render.go Pfp (MIT).

type pfp struct{}

func (pfp) Name() string     { return "pfp" }
func (pfp) DefaultSize() int { return 128 }
func (pfp) Prepare(p skintype.Params) (skintype.RenderFunc, error) {
	back, mirror, err := p.ViewMirror()
	if err != nil {
		return nil, err
	}
	o, err := p.Layers()
	if err != nil {
		return nil, err
	}
	return func(s *skin.Skin, _ bool, size int) *image.NRGBA {
		const dim = 20
		k := s.K
		c := imgutil.New(dim*k, dim*k)
		legacy := s.Legacy()
		blit := func(sx, sy, w, h, dx, dy int) {
			imgutil.Over(c, imgutil.Crop(s.Image, sx*k, sy*k, w*k, h*k), dx*k, dy*k)
		}
		hat := !s.HatFullyOpaque() && o.Hat
		over := !legacy

		if !back {
			blit(8, 9, 7, 7, 8, 4)
			blit(5, 9, 3, 7, 5, 4)
			if legacy {
				blit(44, 20, 3, 7, 12, 13)
			} else {
				blit(36, 52, 3, 7, 12, 13)
			}
			blit(21, 20, 6, 1, 7, 11)
			blit(20, 21, 8, 8, 6, 12)
			blit(44, 20, 3, 7, 5, 13)

			if hat {
				blit(40, 9, 7, 7, 8, 4)
				blit(33, 9, 3, 7, 5, 4)
			}
			if over {
				if o.LeftSleeve {
					blit(52, 52, 3, 7, 12, 13)
				}
				if o.RightSleeve {
					blit(52, 36, 3, 7, 5, 13)
				}
				if o.Jacket {
					blit(20, 37, 8, 8, 6, 12)
					blit(21, 36, 6, 1, 7, 11)
				}
			}
		} else {
			// Seen from behind: the player's left side is on the left of the image.
			blit(24, 9, 7, 7, 8, 4)
			blit(21, 9, 3, 7, 5, 4)
			blit(52, 20, 3, 7, 12, 13)
			blit(33, 20, 6, 1, 7, 11)
			blit(32, 21, 8, 8, 6, 12)
			if legacy {
				blit(52, 20, 3, 7, 5, 13)
			} else {
				blit(44, 52, 3, 7, 5, 13)
			}

			if hat {
				blit(56, 9, 7, 7, 8, 4)
				blit(53, 9, 3, 7, 5, 4)
			}
			if over {
				if o.RightSleeve {
					blit(52, 36, 3, 7, 12, 13)
				}
				if o.LeftSleeve {
					blit(60, 52, 3, 7, 5, 13)
				}
				if o.Jacket {
					blit(32, 37, 8, 8, 6, 12)
					blit(33, 36, 6, 1, 7, 11)
				}
			}
		}

		for y := 0; y < dim*k; y++ {
			for x := 0; x < dim*k; x++ {
				p := c.NRGBAAt(x, y)
				if p.A == 0 {
					continue
				}
				// Position in vanilla pixels, so the diagonal shading looks the same at any resolution.
				k := 1 - (float64(x)+float64(y))/float64(k)*60.0/float64(2*(dim-1))/255
				p.R, p.G, p.B = uint8(float64(p.R)*k), uint8(float64(p.G)*k), uint8(float64(p.B)*k)
				c.SetNRGBA(x, y, p)
			}
		}
		img := imgutil.Nearest(c, size, size)
		if mirror {
			img = imgutil.FlipH(img)
		}
		return img
	}, nil
}
