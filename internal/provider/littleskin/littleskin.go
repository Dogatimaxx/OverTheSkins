// Package littleskin is the LittleSkin skin provider.
package littleskin

import (
	"context"

	"github.com/overtheskins/overtheskins/internal/provider"
	"github.com/overtheskins/overtheskins/internal/provider/yggdrasil"
	"github.com/overtheskins/overtheskins/internal/skin"
)

func init() {
	provider.Register(&LittleSkin{c: yggdrasil.New("LittleSkin", "https://littleskin.cn/api/yggdrasil")})
}

type LittleSkin struct{ c *yggdrasil.Client }

func (*LittleSkin) Name() string { return "littleskin" }
func (*LittleSkin) ID() int      { return 7 }

func (p *LittleSkin) FetchUUID(ctx context.Context, id string) (*skin.Skin, error) {
	return p.c.FetchUUID(ctx, id)
}

func (p *LittleSkin) FetchTextureID(ctx context.Context, tid string) (*skin.Skin, error) {
	return p.c.FetchTextureID(ctx, tid)
}

func (p *LittleSkin) Fetch(ctx context.Context, player string) (*skin.Skin, error) {
	return p.c.Fetch(ctx, player)
}
