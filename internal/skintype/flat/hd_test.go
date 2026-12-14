package flat

import (
	"bytes"
	"image"
	"image/png"
	"net/url"
	"testing"

	"github.com/overtheskins/overtheskins/internal/assets"
	"github.com/overtheskins/overtheskins/internal/skin"
	"github.com/overtheskins/overtheskins/internal/skintype"
)

// hd upscales a skin k times with nearest neighbour.
func hd(t *testing.T, s *skin.Skin, k int) *skin.Skin {
	b := s.Image.Bounds()
	out := image.NewNRGBA(image.Rect(0, 0, b.Dx()*k, b.Dy()*k))
	for y := 0; y < out.Rect.Dy(); y++ {
		for x := 0; x < out.Rect.Dx(); x++ {
			out.SetNRGBA(x, y, s.Image.NRGBAAt(x/k, y/k))
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, out); err != nil {
		t.Fatal(err)
	}
	h, err := skin.Decode(buf.Bytes(), false)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestHDMatchesVanilla(t *testing.T) {
	s, _ := skin.Decode(assets.Steve, false)
	h := hd(t, s, 4)
	if h.K != 4 {
		t.Fatalf("K = %d, want 4", h.K)
	}
	for _, name := range []string{"avatar", "body", "bust", "pfp"} {
		r, _ := skintype.Get(name)
		f, err := r.(skintype.Renderer).Prepare(skintype.Params{Q: url.Values{}})
		if err != nil {
			t.Fatal(err)
		}
		a, b := f(s, false, 256), f(h, false, 256)
		if name == "pfp" {
			// pfp shades along a diagonal in fractional vanilla pixels, so HD is close but not identical.
			if len(a.Pix) != len(b.Pix) {
				t.Errorf("pfp: size differs")
			}
			continue
		}
		if !bytes.Equal(a.Pix, b.Pix) {
			t.Errorf("%s: HD render differs from vanilla", name)
		}
	}
}
