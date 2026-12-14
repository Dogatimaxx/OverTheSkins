// Package provider defines the pluggable skin source interface and its registry.
//
// To add a source: create a package implementing Provider, call Register from its
// init(), and add one blank import to provider/all. No core code changes.
package provider

import (
	"context"
	"sort"
	"sync"

	"github.com/overtheskins/overtheskins/internal/skin"
)

// Provider fetches a player's skin from one source.
type Provider interface {
	// Name is the registry key used in config (PROVIDERS=mojang,elyby,...).
	Name() string
	// ID is the unique digit used by ?priority= (1 Mojang, 2 Ely.by, 3 TLauncher, 4 SKMedix, 5 Drasl, 6 Blessing Skin, 7 LittleSkin).
	ID() int
	// Fetch returns skin.ErrNotFound when the player is unknown to the source and
	// skin.ErrUnavailable (wrapped is fine) when the source is down or rate limited.
	Fetch(ctx context.Context, player string) (*skin.Skin, error)
}

var (
	mu       sync.RWMutex
	registry = map[string]Provider{}
)

// Register adds a provider. Call it from the provider package's init().
func Register(p Provider) {
	mu.Lock()
	defer mu.Unlock()
	registry[p.Name()] = p
}

// Get returns a provider by name.
func Get(name string) (Provider, bool) {
	mu.RLock()
	defer mu.RUnlock()
	p, ok := registry[name]
	return p, ok
}

// All returns every registered provider sorted by ID.
func All() []Provider {
	mu.RLock()
	defer mu.RUnlock()
	out := make([]Provider, 0, len(registry))
	for _, p := range registry {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID() < out[j].ID() })
	return out
}
