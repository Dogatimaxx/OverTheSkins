// Package iso holds the software-rendered 3D skin types: 3dpfp, isohead, isobust, isobody.
package iso

import (
	"image"
	"math"
	"sync"

	"github.com/overtheskins/overtheskins/internal/skin"
	"github.com/overtheskins/overtheskins/internal/skintype"
)

const (
	camElev, camAzim, camFov = 33.0, -38.0, 32.0
	isoElev, isoAzim         = 35.264, -45.0
	radius                   = 14.0
)

func init() {
	skintype.Register(kind{"3dpfp", 256, bigHead, camAzim, camElev})
	skintype.Register(kind{"isohead", 256, head, isoAzim, isoElev})
	skintype.Register(kind{"isobust", 256, isoBust, isoAzim, isoElev})
	skintype.Register(kind{"isobody", 256, isoBody, isoAzim, isoElev})
}

type kind struct {
	name       string
	size       int
	mode       mode
	yaw, pitch float64
}

func (k kind) Name() string     { return k.name }
func (k kind) DefaultSize() int { return k.size }
func (k kind) Smooth() bool     { return true }

func (k kind) Prepare(p skintype.Params) (skintype.RenderFunc, error) {
	yaw, err := p.Angle("yaw", -360, 360)
	if err != nil {
		return nil, err
	}
	pitch, err := p.Angle("pitch", -90, 90)
	if err != nil {
		return nil, err
	}
	layers, err := p.Layers()
	if err != nil {
		return nil, err
	}
	az, el := k.yaw, k.pitch
	if yaw != nil {
		az = *yaw
	}
	if pitch != nil {
		el = *pitch
	}
	return func(s *skin.Skin, slim bool, size int) *image.NRGBA {
		return render(s, size, slim, az, el, k.mode, layers)
	}, nil
}

func render(s *skin.Skin, size int, slim bool, azimDeg, elevDeg float64, m mode, o skintype.Layers) *image.NRGBA {
	isometric := m != bigHead
	outSize := clampInt(size, 64, 2048)
	// Keep the supersampled buffer under 2048px a side so antialiasing a huge render isn't costly.
	ss := max(1, min(clampInt(o.AA, 1, 4), 2048/outSize))
	w, h := outSize*ss, outSize*ss

	tex := newTexture(s)
	legacy := s.Legacy()
	opaqueHat := s.HatFullyOpaque()
	var parts []part
	switch m {
	case head:
		parts = headParts(opaqueHat || !o.Hat)
	case isoBust:
		parts = isoParts(slim, legacy, opaqueHat, o, true)
	case isoBody:
		parts = isoParts(slim, legacy, opaqueHat, o, false)
	default:
		parts = bigHeadParts(slim, legacy, opaqueHat, o)
	}
	isoTargetY, isoHalf := 0.0, 8.4
	switch m {
	case isoBust:
		isoTargetY, isoHalf = 25, 10
	case isoBody:
		isoTargetY, isoHalf = 16, 17.5
	}

	elev, azim, fov := deg(elevDeg), deg(azimDeg), deg(camFov)
	target := vec{0, 9.5, 0}
	dist := radius / math.Sin(fov/2) * 1.05
	if isometric {
		target = vec{0, isoTargetY, 0}
		dist = 60
	}
	eye := vec{
		target[0] + dist*math.Cos(elev)*math.Sin(azim),
		target[1] + dist*math.Sin(elev),
		target[2] + dist*math.Cos(elev)*math.Cos(azim),
	}
	view := lookAt(eye, target, vec{0, 1, 0})
	var proj mat
	if isometric {
		proj = ortho(isoHalf, 1, 200)
	} else {
		proj = perspective(fov, float64(w)/float64(h), 0.1, 1000)
	}

	bufs := getBuffers(w * h)
	defer bufPool.Put(bufs)
	color, zbuf := bufs.color, bufs.z
	light := norm(vec{-0.45, 0.85, 0.55})
	const amb, dif = 0.5, 0.55

	for _, pt := range parts {
		g := pt.g
		vcount := len(g.pos) / 3
		wp := make([]vec, vcount)
		wn := make([]vec, vcount)
		for i := 0; i < vcount; i++ {
			p := tPoint(pt.m, g.pos[i*3], g.pos[i*3+1], g.pos[i*3+2])
			wp[i] = vec{p[0], p[1], p[2]}
			wn[i] = norm(tDir(pt.m, g.nrm[i*3], g.nrm[i*3+1], g.nrm[i*3+2]))
		}
		for t := 0; t < len(g.idx); t += 3 {
			tri := [3]int{g.idx[t], g.idx[t+1], g.idx[t+2]}
			var verts [3]vertex
			for j, vi := range tri {
				cv := tPoint(view, wp[vi][0], wp[vi][1], wp[vi][2])
				cp := tPoint(proj, cv[0], cv[1], cv[2])
				cw := cp[3]
				if cw == 0 {
					cw = 1e-6
				}
				verts[j] = vertex{
					(cp[0]/cw*0.5 + 0.5) * float64(w),
					(1 - (cp[1]/cw*0.5 + 0.5)) * float64(h),
					cp[2] / cw, 1 / cw,
					g.uv[vi*2], g.uv[vi*2+1],
				}
			}
			nrm := wn[tri[0]]
			te := norm(sub(eye, wp[tri[0]]))
			if dot(nrm, te) < 0 {
				nrm = vec{-nrm[0], -nrm[1], -nrm[2]}
			}
			shade := amb + dif*math.Max(0, dot(nrm, light))
			raster(verts, color, zbuf, w, h, tex, shade, pt.mask)
		}
	}

	img := image.NewNRGBA(image.Rect(0, 0, outSize, outSize))
	n := ss * ss
	for y := 0; y < outSize; y++ {
		for x := 0; x < outSize; x++ {
			var r, g, b, a int
			for dy := 0; dy < ss; dy++ {
				for dx := 0; dx < ss; dx++ {
					si := ((y*ss+dy)*w + (x*ss + dx)) * 4
					r += int(color[si])
					g += int(color[si+1])
					b += int(color[si+2])
					a += int(color[si+3])
				}
			}
			i := img.PixOffset(x, y)
			img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = byte(r/n), byte(g/n), byte(b/n), byte(a/n)
		}
	}
	return img
}

// buffers are the per-render supersampled colour and depth planes, reused between renders.
type buffers struct {
	color []byte
	z     []float32
}

var bufPool sync.Pool

// getBuffers returns cleared buffers for n pixels: transparent colour, infinite depth.
func getBuffers(n int) *buffers {
	b, _ := bufPool.Get().(*buffers)
	if b == nil || cap(b.z) < n {
		b = &buffers{color: make([]byte, n*4), z: make([]float32, n)}
	}
	b.color, b.z = b.color[:n*4], b.z[:n]
	clear(b.color)
	inf := float32(math.Inf(1))
	for i := range b.z {
		b.z[i] = inf
	}
	return b
}
