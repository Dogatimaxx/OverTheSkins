package iso

import (
	"bytes"
	"image"
	"image/png"
	"testing"

	"github.com/overtheskins/overtheskins/internal/assets"
	"github.com/overtheskins/overtheskins/internal/skin"
	"github.com/overtheskins/overtheskins/internal/skintype"
)

func TestHDMatchesVanilla(t *testing.T) {
	s, _ := skin.Decode(assets.Steve, false)
	const k = 4
	b := s.Image.Bounds()
	up := image.NewNRGBA(image.Rect(0, 0, b.Dx()*k, b.Dy()*k))
	for y := 0; y < up.Rect.Dy(); y++ {
		for x := 0; x < up.Rect.Dx(); x++ {
			up.SetNRGBA(x, y, s.Image.NRGBAAt(x/k, y/k))
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, up)
	h, err := skin.Decode(buf.Bytes(), false)
	if err != nil || h.K != k {
		t.Fatalf("decode: %v K=%d", err, h.K)
	}
	o := skintype.Layers{Hat: true, Jacket: true, LeftSleeve: true, RightSleeve: true, LeftPants: true, RightPants: true, AA: 1}
	for _, m := range []mode{head, isoBust, isoBody, bigHead} {
		a := render(s, 128, false, 30, 20, m, o)
		c := render(h, 128, false, 30, 20, m, o)
		if !bytes.Equal(a.Pix, c.Pix) {
			t.Errorf("mode %v: HD differs", m)
		}
	}
}
