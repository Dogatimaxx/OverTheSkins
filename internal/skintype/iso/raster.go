package iso

import (
	"image"
	"math"
	"sync"

	"github.com/overtheskins/overtheskins/internal/skin"
)

// Small software rasterizer (no GPU). Port of tinybrickboy/mcskin-api internal/render/tiny3d.go (MIT).

const atlas = 64

type (
	vec [3]float64
	mat [16]float64 // column-major 4x4
)

type geometry struct {
	pos, nrm, uv []float64
	idx          []int
}

type part struct {
	g    *geometry
	m    mat
	mask bool
}

// texture is the skin resampled into a square (64*K)^2 buffer so the 64-unit atlas
// coordinates also address HD skins; rows below a legacy skin's height stay transparent.
type texture struct {
	n   int
	pix []byte
}

func newTexture(s *skin.Skin) *texture {
	n := 64 * s.K
	if b := s.Image.Bounds(); b.Min == (image.Point{}) && b.Dx() == n && b.Dy() == n && s.Image.Stride == n*4 {
		return &texture{n: n, pix: s.Image.Pix} // already the square layout: read in place
	}
	t := &texture{n: n, pix: make([]byte, n*n*4)}
	b := s.Image.Bounds()
	for y := 0; y < min(b.Dy(), n); y++ {
		for x := 0; x < min(b.Dx(), n); x++ {
			p := s.Image.NRGBAAt(x, y)
			i := (y*n + x) * 4
			t.pix[i], t.pix[i+1], t.pix[i+2], t.pix[i+3] = p.R, p.G, p.B, p.A
		}
	}
	return t
}

func (t *texture) sample(u, v float64) (r, g, b, a byte) {
	x := clampInt(int(math.Floor(u*float64(t.n))), 0, t.n-1)
	y := clampInt(int(math.Floor(v*float64(t.n))), 0, t.n-1)
	i := (y*t.n + x) * 4
	return t.pix[i], t.pix[i+1], t.pix[i+2], t.pix[i+3]
}

func clampInt(v, lo, hi int) int { return max(lo, min(hi, v)) }

type boxKey struct {
	size, tex [3]float64
	origin    [2]float64
	keep      float64
}

var boxMemo sync.Map // boxKey -> *geometry; meshes are read-only once built

// box returns the (shared, read-only) box mesh whose face UVs come from a Minecraft skin atlas region.
func box(size [3]float64, origin [2]float64, tex [3]float64, keep float64) *geometry {
	k := boxKey{size, tex, origin, keep}
	if g, ok := boxMemo.Load(k); ok {
		return g.(*geometry)
	}
	g := buildBox(size, origin, tex, keep)
	boxMemo.Store(k, g)
	return g
}

func buildBox(size [3]float64, origin [2]float64, tex [3]float64, keep float64) *geometry {
	a, b, c := size[0]/2, size[1]/2, size[2]/2
	u0, v0 := origin[0], origin[1]
	tw, th, td := tex[0], tex[1], tex[2]

	type face struct {
		n [3]float64
		v [4][3]float64
		r [4]float64
	}
	faces := []face{
		{[3]float64{0, 0, 1}, [4][3]float64{{-a, b, c}, {a, b, c}, {a, -b, c}, {-a, -b, c}}, [4]float64{u0 + td, v0 + td, tw, th}},
		{[3]float64{0, 0, -1}, [4][3]float64{{a, b, -c}, {-a, b, -c}, {-a, -b, -c}, {a, -b, -c}}, [4]float64{u0 + 2*td + tw, v0 + td, tw, th}},
		{[3]float64{1, 0, 0}, [4][3]float64{{a, b, c}, {a, b, -c}, {a, -b, -c}, {a, -b, c}}, [4]float64{u0 + td + tw, v0 + td, td, th}},
		{[3]float64{-1, 0, 0}, [4][3]float64{{-a, b, -c}, {-a, b, c}, {-a, -b, c}, {-a, -b, -c}}, [4]float64{u0, v0 + td, td, th}},
		{[3]float64{0, 1, 0}, [4][3]float64{{-a, b, -c}, {a, b, -c}, {a, b, c}, {-a, b, c}}, [4]float64{u0 + td, v0, tw, td}},
		{[3]float64{0, -1, 0}, [4][3]float64{{-a, -b, c}, {a, -b, c}, {a, -b, -c}, {-a, -b, -c}}, [4]float64{u0 + td + tw, v0, tw, td}},
	}
	g := &geometry{}
	k := 0
	for _, f := range faces {
		r := f.r
		if keep < 1 && f.n[1] == 0 {
			r[3] *= keep
		}
		uL, uR := r[0]/atlas, (r[0]+r[2])/atlas
		vT, vB := r[1]/atlas, (r[1]+r[3])/atlas
		uvs := [4][2]float64{{uL, vT}, {uR, vT}, {uR, vB}, {uL, vB}}
		for i := 0; i < 4; i++ {
			g.pos = append(g.pos, f.v[i][:]...)
			g.nrm = append(g.nrm, f.n[:]...)
			g.uv = append(g.uv, uvs[i][:]...)
		}
		g.idx = append(g.idx, k, k+1, k+2, k, k+2, k+3)
		k += 4
	}
	return g
}

type vertex struct{ sx, sy, z, iw, u, v float64 }

func raster(v [3]vertex, color []byte, zbuf []float32, w, h int, tex *texture, shade float64, mask bool) {
	a, b, c := v[0], v[1], v[2]
	minX := clampInt(int(math.Floor(math.Min(a.sx, math.Min(b.sx, c.sx)))), 0, w-1)
	maxX := clampInt(int(math.Ceil(math.Max(a.sx, math.Max(b.sx, c.sx)))), 0, w-1)
	minY := clampInt(int(math.Floor(math.Min(a.sy, math.Min(b.sy, c.sy)))), 0, h-1)
	maxY := clampInt(int(math.Ceil(math.Max(a.sy, math.Max(b.sy, c.sy)))), 0, h-1)

	area := (b.sx-a.sx)*(c.sy-a.sy) - (b.sy-a.sy)*(c.sx-a.sx)
	if math.Abs(area) < 1e-9 {
		return
	}
	inv := 1 / area
	// Barycentric weights are linear in the pixel position: precompute the per-pixel
	// steps once per triangle instead of redoing the cross products for every pixel.
	dw0x, dw1x := -(c.sy-b.sy)*inv, -(a.sy-c.sy)*inv
	ua, ub, uc := a.u*a.iw, b.u*b.iw, c.u*c.iw
	va, vb, vc := a.v*a.iw, b.v*b.iw, c.v*c.iw
	fn := float64(tex.n)
	nmax := tex.n - 1
	for y := minY; y <= maxY; y++ {
		py := float64(y) + 0.5
		px := float64(minX) + 0.5
		w0 := ((b.sx-px)*(c.sy-py) - (b.sy-py)*(c.sx-px)) * inv
		w1 := ((c.sx-px)*(a.sy-py) - (c.sy-py)*(a.sx-px)) * inv
		row := y * w
		for x := minX; x <= maxX; x, w0, w1 = x+1, w0+dw0x, w1+dw1x {
			w2 := 1 - w0 - w1
			if (w0 < 0 || w1 < 0 || w2 < 0) && (w0 > 0 || w1 > 0 || w2 > 0) {
				continue
			}
			z := float32(w0*a.z + w1*b.z + w2*c.z)
			zi := row + x
			if z >= zbuf[zi] {
				continue
			}
			rw := 1 / (w0*a.iw + w1*b.iw + w2*c.iw)
			u := (w0*ua + w1*ub + w2*uc) * rw
			vv := (w0*va + w1*vb + w2*vc) * rw
			tx := min(max(int(u*fn), 0), nmax)
			ty := min(max(int(vv*fn), 0), nmax)
			ti := (ty*tex.n + tx) * 4
			p := tex.pix[ti : ti+4 : ti+4]
			if mask && p[3] < 128 {
				continue
			}
			zbuf[zi] = z
			ci := zi * 4
			color[ci] = clamp8(float64(p[0]) * shade)
			color[ci+1] = clamp8(float64(p[1]) * shade)
			color[ci+2] = clamp8(float64(p[2]) * shade)
			color[ci+3] = 255
		}
	}
}

func clamp8(f float64) byte {
	if f <= 0 {
		return 0
	}
	if f >= 255 {
		return 255
	}
	return byte(f)
}

// ---- linear algebra ----

func deg(d float64) float64 { return d * math.Pi / 180 }

func mul(a, b mat) mat {
	var o mat
	for c := 0; c < 4; c++ {
		for r := 0; r < 4; r++ {
			var s float64
			for k := 0; k < 4; k++ {
				s += a[k*4+r] * b[c*4+k]
			}
			o[c*4+r] = s
		}
	}
	return o
}

func translate(x, y, z float64) mat { return mat{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, x, y, z, 1} }

func rotX(a float64) mat {
	c, s := math.Cos(a), math.Sin(a)
	return mat{1, 0, 0, 0, 0, c, s, 0, 0, -s, c, 0, 0, 0, 0, 1}
}

func tPoint(m mat, x, y, z float64) [4]float64 {
	return [4]float64{
		m[0]*x + m[4]*y + m[8]*z + m[12],
		m[1]*x + m[5]*y + m[9]*z + m[13],
		m[2]*x + m[6]*y + m[10]*z + m[14],
		m[3]*x + m[7]*y + m[11]*z + m[15],
	}
}

func tDir(m mat, x, y, z float64) vec {
	return vec{
		m[0]*x + m[4]*y + m[8]*z,
		m[1]*x + m[5]*y + m[9]*z,
		m[2]*x + m[6]*y + m[10]*z,
	}
}

func perspective(fovy, aspect, near, far float64) mat {
	f := 1 / math.Tan(fovy/2)
	nf := 1 / (near - far)
	return mat{f / aspect, 0, 0, 0, 0, f, 0, 0, 0, 0, (far + near) * nf, -1, 0, 0, 2 * far * near * nf, 0}
}

func ortho(half, near, far float64) mat {
	nf := 1 / (near - far)
	return mat{1 / half, 0, 0, 0, 0, 1 / half, 0, 0, 0, 0, 2 * nf, 0, 0, 0, (far + near) * nf, 1}
}

func sub(a, b vec) vec { return vec{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func cross(a, b vec) vec {
	return vec{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}
func dot(a, b vec) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }

func norm(a vec) vec {
	l := math.Sqrt(dot(a, a))
	if l == 0 {
		l = 1
	}
	return vec{a[0] / l, a[1] / l, a[2] / l}
}

func lookAt(eye, center, up vec) mat {
	z := norm(sub(eye, center))
	x := norm(cross(up, z))
	y := cross(z, x)
	return mat{
		x[0], y[0], z[0], 0,
		x[1], y[1], z[1], 0,
		x[2], y[2], z[2], 0,
		-dot(x, eye), -dot(y, eye), -dot(z, eye), 1,
	}
}
