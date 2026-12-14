// Package drasl is the Drasl skin provider.
package drasl

import (
	"context"
	"os"
	"strings"

	"github.com/overtheskins/overtheskins/internal/provider"
	"github.com/overtheskins/overtheskins/internal/provider/yggdrasil"
	"github.com/overtheskins/overtheskins/internal/skin"
)

func init() {
	provider.Register(&Drasl{c: yggdrasil.New("Drasl", draslRoot())})
}

type Drasl struct{ c *yggdrasil.Client }

func (*Drasl) Name() string { return "drasl" }
func (*Drasl) ID() int      { return 5 }

func (p *Drasl) FetchUUID(ctx context.Context, id string) (*skin.Skin, error) {
	return p.c.FetchUUID(ctx, id)
}

func (p *Drasl) FetchCape(ctx context.Context, player string) ([]byte, error) {
	return p.c.FetchCape(ctx, player)
}

func (p *Drasl) Fetch(ctx context.Context, player string) (*skin.Skin, error) {
	return p.c.Fetch(ctx, player)
}

// draslRoot builds the API root from DRASL_URL (the base URL of your Drasl
// instance, e.g. https://drasl.example.com). Unset disables the provider.
func draslRoot() string {
	u := strings.TrimRight(strings.TrimSpace(os.Getenv("DRASL_URL")), "/")
	if u == "" {
		return ""
	}
	return u + "/authlib-injector"
}
