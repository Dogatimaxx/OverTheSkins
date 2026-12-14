// Package extrasites adds up to two more Blessing Skin servers from the environment:
// EXTRA_BLESSING_SITES="https://skin.example.com,https://other.example.org".
// They register as "extra1" (priority 8) and "extra2" (priority 9) and are appended to
// the default provider order by the config package.
package extrasites

import (
	"context"
	"os"
	"strings"

	"github.com/overtheskins/overtheskins/internal/provider"
	"github.com/overtheskins/overtheskins/internal/provider/blessing"
	"github.com/overtheskins/overtheskins/internal/skin"
)

func init() {
	var sites []string
	for _, s := range strings.Split(os.Getenv("EXTRA_BLESSING_SITES"), ",") {
		if s = strings.TrimSpace(s); s != "" {
			sites = append(sites, s)
		}
	}
	for i := 0; i < len(sites) && i < 2; i++ {
		if c := blessing.New("Extra "+sites[i], sites[i]); c != nil {
			provider.Register(&Site{name: "extra" + string(rune('1'+i)), id: 8 + i, c: c})
		}
	}
}

type Site struct {
	name string
	id   int
	c    *blessing.Site
}

func (s *Site) Name() string { return s.name }
func (s *Site) ID() int      { return s.id }

func (s *Site) Fetch(ctx context.Context, player string) (*skin.Skin, error) {
	return s.c.Fetch(ctx, player)
}
func (s *Site) FetchUUID(ctx context.Context, id string) (*skin.Skin, error) {
	return s.c.FetchUUID(ctx, id)
}
func (s *Site) FetchTextureID(ctx context.Context, tid string) (*skin.Skin, error) {
	return s.c.FetchTextureID(ctx, tid)
}
func (s *Site) FetchCape(ctx context.Context, player string) ([]byte, error) {
	return s.c.FetchCape(ctx, player)
}
