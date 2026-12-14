// Package service resolves a player to a skin across providers, with caching and request coalescing.
package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/overtheskins/overtheskins/internal/assets"
	"github.com/overtheskins/overtheskins/internal/cache"
	"github.com/overtheskins/overtheskins/internal/provider"
	"github.com/overtheskins/overtheskins/internal/skin"
)

type Status int

const (
	Found Status = iota
	NotFound
	Unavailable
)

type Result struct {
	Status Status
	Skin   *skin.Skin
}

const (
	hitTTL         = 10 * time.Minute
	missTTL        = 2 * time.Minute
	unavailableTTL = 20 * time.Second // short: an outage should be retried soon, but not by every request
	lookupTimeout  = 25 * time.Second
)

type call struct {
	done chan struct{}
	res  Result
}

type Service struct {
	order    []provider.Provider
	cache    *cache.Cache[Result]
	mu       sync.Mutex
	inflight map[string]*call
	steve    *skin.Skin
}

// New builds a service whose default provider order is names.
func New(names []string) (*Service, error) {
	var order []provider.Provider
	for _, n := range names {
		p, ok := provider.Get(n)
		if !ok {
			return nil, fmt.Errorf("unknown provider %q", n)
		}
		order = append(order, p)
	}
	if len(order) == 0 {
		return nil, fmt.Errorf("no providers configured")
	}
	steve, err := skin.Decode(assets.Steve, false)
	if err != nil {
		return nil, fmt.Errorf("bundled default skin: %w", err)
	}
	return &Service{order: order, cache: cache.New[Result](20000, nil), inflight: map[string]*call{}, steve: steve}, nil
}

// Default is the bundled Steve skin.
func (s *Service) Default() *skin.Skin { return s.steve }

// Order applies ?priority= (distinct provider IDs, e.g. "213"); unlisted providers follow in default order.
// ok is false for repeated or unknown digits.
func (s *Service) Order(priority string) (order []provider.Provider, ok bool) {
	if priority == "" {
		return s.order, true
	}
	seen := map[int]bool{}
	for _, ch := range priority {
		id := int(ch - '0')
		var p provider.Provider
		for _, c := range s.order {
			if ch >= '0' && ch <= '9' && c.ID() == id {
				p = c
			}
		}
		if p == nil || seen[id] {
			return nil, false
		}
		seen[id] = true
		order = append(order, p)
	}
	for _, p := range s.order {
		if !seen[p.ID()] {
			order = append(order, p)
		}
	}
	return order, true
}

// Lookup finds the player's skin. Concurrent lookups for the same key share one upstream run.
func (s *Service) Lookup(ctx context.Context, player, priority string) Result {
	order, ok := s.Order(priority)
	if !ok {
		order = s.order
	}
	if id, isUUID := provider.ParseUUID(player); isUUID {
		player = id // dashed and plain forms share one cache entry
	}
	var ids strings.Builder
	for _, p := range order {
		fmt.Fprint(&ids, p.ID())
	}
	key := strings.ToLower(player) + ":" + ids.String()

	if r, ok := s.cache.Get(key); ok {
		return r
	}
	s.mu.Lock()
	c, running := s.inflight[key]
	if !running {
		c = &call{done: make(chan struct{})}
		s.inflight[key] = c
		// Not tied to this caller's context, so one client hanging up doesn't fail the others.
		go s.run(key, c, player, order)
	}
	s.mu.Unlock()

	select {
	case <-c.done:
		return c.res
	case <-ctx.Done():
		return Result{Status: Unavailable}
	}
}

func (s *Service) run(key string, c *call, player string, order []provider.Provider) {
	ctx, cancel := context.WithTimeout(context.Background(), lookupTimeout)
	defer cancel()
	res, degraded := query(ctx, player, order)
	ttl := hitTTL
	switch {
	case res.Status == Found && degraded:
		ttl = unavailableTTL // may not be the player's real skin
	case res.Status == NotFound:
		ttl = missTTL
	case res.Status == Unavailable:
		ttl = unavailableTTL
	}
	s.cache.Set(key, res, ttl)
	c.res = res
	s.mu.Lock()
	delete(s.inflight, key)
	s.mu.Unlock()
	close(c.done)
}

func query(ctx context.Context, player string, order []provider.Provider) (Result, bool) {
	unavailable := false
	id, isUUID := provider.ParseUUID(player)
	tid, isTID := provider.ParseTextureID(player)
	for _, p := range order {
		var sk *skin.Skin
		var err error
		if isTID {
			tp, ok := p.(provider.TextureIDProvider)
			if !ok {
				continue
			}
			sk, err = tp.FetchTextureID(ctx, tid)
		} else if isUUID {
			up, ok := p.(provider.UUIDProvider)
			if !ok {
				continue
			}
			sk, err = up.FetchUUID(ctx, id)
		} else {
			sk, err = p.Fetch(ctx, player)
		}
		if err == nil && sk != nil {
			sk.Source = p.Name()
			return Result{Found, sk}, unavailable
		}
		if err != nil && !errors.Is(err, skin.ErrNotFound) {
			unavailable = true
		}
	}
	if unavailable {
		return Result{Status: Unavailable}, true
	}
	return Result{Status: NotFound}, false
}
