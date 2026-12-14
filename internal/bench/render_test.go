package bench

import (
	"bytes"
	"fmt"
	"image/png"
	"net/url"
	"testing"

	"github.com/overtheskins/overtheskins/internal/assets"
	"github.com/overtheskins/overtheskins/internal/skin"
	"github.com/overtheskins/overtheskins/internal/skintype"
	_ "github.com/overtheskins/overtheskins/internal/skintype/all"
)

func BenchmarkRender(b *testing.B) {
	sk, _ := skin.Decode(assets.Steve, false)
	for _, name := range skintype.Names() {
		t, _ := skintype.Get(name)
		rd, ok := t.(skintype.Renderer)
		if !ok {
			continue
		}
		f, err := rd.Prepare(skintype.Params{Q: url.Values{}})
		if err != nil {
			continue
		}
		for _, size := range []int{64, 256, 512} {
			b.Run(fmt.Sprintf("%s/%d", name, size), func(b *testing.B) {
				b.ReportAllocs()
				for i := 0; i < b.N; i++ {
					f(sk, false, size)
				}
			})
		}
	}
}

func BenchmarkEncode(b *testing.B) {
	sk, _ := skin.Decode(assets.Steve, false)
	t, _ := skintype.Get("isobody")
	f, _ := t.(skintype.Renderer).Prepare(skintype.Params{Q: url.Values{}})
	img := f(sk, false, 512)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		var buf bytes.Buffer
		png.Encode(&buf, img)
	}
}
