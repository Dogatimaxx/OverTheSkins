// Package imgutil holds small NRGBA helpers shared by renderers.
package imgutil

import (
	"image"
	"image/draw"

	xdraw "golang.org/x/image/draw"
)

func New(w, h int) *image.NRGBA { return image.NewNRGBA(image.Rect(0, 0, w, h)) }

// Crop copies a region; pixels outside src are transparent.
func Crop(src *image.NRGBA, x, y, w, h int) *image.NRGBA {
	out := New(w, h)
	for yy := 0; yy < h; yy++ {
		for xx := 0; xx < w; xx++ {
			out.SetNRGBA(xx, yy, src.NRGBAAt(x+xx, y+yy))
		}
	}
	return out
}

// Over alpha-composites src onto dst with its top-left at (x, y).
func Over(dst *image.NRGBA, src image.Image, x, y int) {
	b := src.Bounds()
	r := image.Rect(x, y, x+b.Dx(), y+b.Dy())
	draw.Draw(dst, r, src, b.Min, draw.Over)
}

func FlipH(src *image.NRGBA) *image.NRGBA {
	b := src.Bounds()
	out := New(b.Dx(), b.Dy())
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			out.SetNRGBA(b.Dx()-1-x, y, src.NRGBAAt(b.Min.X+x, b.Min.Y+y))
		}
	}
	return out
}

// Nearest scales with nearest neighbour, keeping pixels crisp.
func Nearest(src *image.NRGBA, w, h int) *image.NRGBA {
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	out := New(w, h)
	for y := 0; y < h; y++ {
		sy := (2*y + 1) * sh / (2 * h)
		for x := 0; x < w; x++ {
			sx := (2*x + 1) * sw / (2 * w)
			out.SetNRGBA(x, y, src.NRGBAAt(b.Min.X+sx, b.Min.Y+sy))
		}
	}
	return out
}

// Box downsamples by averaging (alpha-weighted) the source area each target pixel covers.
func Box(src *image.NRGBA, w, h int) *image.NRGBA {
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	out := New(w, h)
	for y := 0; y < h; y++ {
		y0, y1 := y*sh/h, ((y+1)*sh+h-1)/h
		if y1 <= y0 {
			y1 = y0 + 1
		}
		for x := 0; x < w; x++ {
			x0, x1 := x*sw/w, ((x+1)*sw+w-1)/w
			if x1 <= x0 {
				x1 = x0 + 1
			}
			var r, g, bl, a, n int
			for yy := y0; yy < y1; yy++ {
				for xx := x0; xx < x1; xx++ {
					p := src.NRGBAAt(b.Min.X+xx, b.Min.Y+yy)
					r += int(p.R) * int(p.A)
					g += int(p.G) * int(p.A)
					bl += int(p.B) * int(p.A)
					a += int(p.A)
					n++
				}
			}
			if a == 0 {
				continue
			}
			i := out.PixOffset(x, y)
			out.Pix[i], out.Pix[i+1], out.Pix[i+2], out.Pix[i+3] = uint8(r/a), uint8(g/a), uint8(bl/a), uint8(a/n)
		}
	}
	return out
}

// Reframe scales src by scale around the canvas centre and offsets it by (dx, dy); overflow is cropped.
func Reframe(src *image.NRGBA, cw, ch int, scale float64, dx, dy int, smooth bool) *image.NRGBA {
	tw, th := max(1, int(scale*float64(cw)+0.5)), max(1, int(scale*float64(ch)+0.5))
	b := src.Bounds()
	scaled := src
	if b.Dx() != tw || b.Dy() != th {
		if smooth {
			scaled = New(tw, th)
			xdraw.CatmullRom.Scale(scaled, scaled.Bounds(), src, b, xdraw.Src, nil)
		} else {
			scaled = Nearest(src, tw, th)
		}
	}
	canvas := New(cw, ch)
	Over(canvas, scaled, (cw-tw)/2+dx, (ch-th)/2+dy)
	return canvas
}

// Square centres art on a transparent square canvas and scales it to size with nearest neighbour.
func Square(art *image.NRGBA, size int) *image.NRGBA {
	b := art.Bounds()
	side := max(b.Dx(), b.Dy())
	sq := New(side, side)
	Over(sq, art, (side-b.Dx())/2, (side-b.Dy())/2)
	return Nearest(sq, size, size)
}
