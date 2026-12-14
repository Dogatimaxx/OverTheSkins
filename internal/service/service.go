// Package service resolves a player to a skin across providers, with caching and request coalescing.
package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/overtheskins/overtheskins/internal/assets"
	"github.com/overtheskins/overtheskins/internal/cache"
	"github.com/overtheskins/overtheskins/internal/diskcache"
	"github.com/overtheskins/overtheskins/internal/metrics"
	"github.com/overtheskins/overtheskins/internal/provider"
	"github.com/overtheskins/overtheskins/internal/skin"
)

type Status int

const (
	Found Status = iota
	NotFound
	Unavailable
)

// Result is the outcome of a skin or cape lookup. Skin is set for skin lookups, Cape for cape lookups.
type Result struct {
	Status Status
	Skin   *skin.Skin
	Cape   []byte
}

const (
	hitTTL         = 10 * time.Minute
	missTTL        = 2 * time.Minute
	unavailableTTL = 20 * time.Second // short: an outage should be retried soon, but not by every request
	lookupTimeout  = 25 * time.Second
	// DefaultStagger is how long a provider gets before the next one is also asked.
	DefaultStagger = 300 * time.Millisecond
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
	disk     *diskcache.Store
	stagger  time.Duration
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
	return &Service{order: order, cache: cache.New[Result](20000, nil), inflight: map[string]*call{}, steve: steve, stagger: DefaultStagger}, nil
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

// SetDisk makes results survive restarts and lets stale skins answer while sources are down.
func (s *Service) SetDisk(d *diskcache.Store) { s.disk = d }

// SetStagger sets how long a provider is given before the next one is asked as well
// (0 asks all at once). A provider that answers "not found" starts the next at once.
func (s *Service) SetStagger(d time.Duration) { s.stagger = d }

func (s *Service) orderOrDefault(priority string) []provider.Provider {
	order, ok := s.Order(priority)
	if !ok {
		return s.order
	}
	return order
}

func orderKey(order []provider.Provider) string {
	var ids strings.Builder
	for _, p := range order {
		fmt.Fprint(&ids, p.ID())
	}
	return ids.String()
}

// Lookup finds the player's skin. Concurrent lookups for the same key share one upstream run.
func (s *Service) Lookup(ctx context.Context, player, priority string) Result {
	order := s.orderOrDefault(priority)
	if id, isUUID := provider.ParseUUID(player); isUUID {
		player = id // dashed and plain forms share one cache entry
	}
	key := strings.ToLower(player) + ":" + orderKey(order)
	return s.do(ctx, key, func(ctx context.Context) (Result, bool) { return s.query(ctx, player, order) })
}

// LookupCape finds the player's cape from providers that serve one.
func (s *Service) LookupCape(ctx context.Context, player, priority string) Result {
	order := s.orderOrDefault(priority)
	if id, isUUID := provider.ParseUUID(player); isUUID {
		player = id
	}
	key := "cape:" + strings.ToLower(player) + ":" + orderKey(order)
	return s.do(ctx, key, func(ctx context.Context) (Result, bool) { return s.queryCape(ctx, player, order) })
}

func (s *Service) do(ctx context.Context, key string, q func(context.Context) (Result, bool)) Result {
	if r, ok := s.cache.Get(key); ok {
		metrics.Inc("cache_hits_total")
		return r
	}
	s.mu.Lock()
	c, running := s.inflight[key]
	if !running {
		c = &call{done: make(chan struct{})}
		s.inflight[key] = c
		// Not tied to this caller's context, so one client hanging up doesn't fail the others.
		go s.run(key, c, q)
	}
	s.mu.Unlock()

	select {
	case <-c.done:
		return c.res
	case <-ctx.Done():
		return Result{Status: Unavailable}
	}
}

func (s *Service) run(key string, c *call, q func(context.Context) (Result, bool)) {
	ctx, cancel := context.WithTimeout(context.Background(), lookupTimeout)
	defer cancel()

	var stale *Result
	var res Result
	var degraded, fromDisk bool
	if r, age, ok := s.diskGet(key); ok {
		if (r.Status == Found && age < hitTTL) || (r.Status == NotFound && age < missTTL) {
			res, fromDisk = r, true
			metrics.Inc("disk_cache_hits_total")
		} else if r.Status == Found {
			stale = &r
		}
	}
	if !fromDisk {
		metrics.Inc("lookups_total")
		res, degraded = q(ctx)
		switch {
		case res.Status == Unavailable && stale != nil:
			// Every source failed: an old copy beats an error.
			res, degraded = *stale, true
			metrics.Inc("stale_served_total")
		case res.Status != Unavailable && !degraded:
			s.diskSet(key, res)
		}
	}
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

// ---- disk persistence ----

type diskEntry struct {
	Status Status `json:"s"`
	Slim   bool   `json:"m,omitempty"`
	Source string `json:"p,omitempty"`
	PNG    []byte `json:"d,omitempty"`
}

func (s *Service) diskGet(key string) (Result, time.Duration, bool) {
	if s.disk == nil {
		return Result{}, 0, false
	}
	data, stored, ok := s.disk.Get(key)
	if !ok {
		return Result{}, 0, false
	}
	var e diskEntry
	if json.Unmarshal(data, &e) != nil {
		return Result{}, 0, false
	}
	age := time.Since(stored)
	switch {
	case e.Status == NotFound:
		return Result{Status: NotFound}, age, true
	case e.Status != Found:
		return Result{}, 0, false
	case strings.HasPrefix(key, "cape:"):
		return Result{Status: Found, Cape: e.PNG}, age, true
	}
	sk, err := skin.Decode(e.PNG, e.Slim)
	if err != nil {
		return Result{}, 0, false
	}
	sk.Source = e.Source
	return Result{Status: Found, Skin: sk}, age, true
}

func (s *Service) diskSet(key string, r Result) {
	if s.disk == nil {
		return
	}
	e := diskEntry{Status: r.Status}
	if r.Status == Found {
		switch {
		case r.Skin != nil:
			e.PNG, e.Slim, e.Source = r.Skin.PNG, r.Skin.Slim, r.Skin.Source
		case r.Cape != nil:
			e.PNG = r.Cape
		}
	}
	data, err := json.Marshal(e)
	if err == nil {
		err = s.disk.Set(key, data)
	}
	if err != nil {
		slog.Warn("disk cache write failed", "err", err)
	}
}

// ---- querying providers ----

// errSkip marks a provider that cannot answer this kind of request; it is neither a miss nor a failure.
var errSkip = errors.New("provider skipped")

// race asks the providers in priority order, but not strictly one after another:
// the next provider is also started after s.stagger, or at once when the previous
// one answered "not found". The first provider in order that has a result wins,
// so the answer is the same as asking them one by one, only faster.
func (s *Service) race(ctx context.Context, order []provider.Provider, call func(context.Context, provider.Provider) (any, error)) (val any, idx int, unavailable bool) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	n := len(order)
	type res struct {
		val any
		err error
	}
	results := make([]chan res, n)
	began := make([]chan struct{}, n)
	failed := make([]chan struct{}, n)
	for i := range order {
		results[i] = make(chan res, 1)
		began[i] = make(chan struct{})
		failed[i] = make(chan struct{})
	}
	for i, p := range order {
		go func() {
			defer close(began[i]) // unblocks i+1 even on early exit
			if i > 0 {
				select {
				case <-began[i-1]:
				case <-ctx.Done():
				}
				var timer <-chan time.Time
				if s.stagger > 0 {
					t := time.NewTimer(s.stagger)
					defer t.Stop()
					timer = t.C
				} else {
					c := make(chan time.Time)
					close(c)
					timer = c
				}
				select {
				case <-timer:
				case <-failed[i-1]:
				case <-ctx.Done():
				}
			}
			if ctx.Err() != nil {
				results[i] <- res{err: ctx.Err()}
				close(failed[i])
				return
			}
			start := time.Now()
			v, err := call(ctx, p)
			switch {
			case errors.Is(err, errSkip):
			case err == nil:
				metrics.Observe(p.Name(), metrics.Found, time.Since(start), nil)
			case errors.Is(err, skin.ErrNotFound):
				metrics.Observe(p.Name(), metrics.NotFound, time.Since(start), nil)
			case ctx.Err() == nil:
				metrics.Observe(p.Name(), metrics.Failed, time.Since(start), err)
			}
			results[i] <- res{v, err}
			if err != nil {
				close(failed[i])
			}
		}()
	}
	for i := range order {
		var r res
		select {
		case r = <-results[i]:
		case <-ctx.Done():
			return nil, -1, true
		}
		if r.err == nil && r.val != nil {
			return r.val, i, unavailable
		}
		if r.err != nil && !errors.Is(r.err, skin.ErrNotFound) && !errors.Is(r.err, errSkip) {
			unavailable = true
		}
	}
	return nil, -1, unavailable
}

func (s *Service) query(ctx context.Context, player string, order []provider.Provider) (Result, bool) {
	id, isUUID := provider.ParseUUID(player)
	tid, isTID := provider.ParseTextureID(player)
	val, i, unavailable := s.race(ctx, order, func(ctx context.Context, p provider.Provider) (any, error) {
		var sk *skin.Skin
		var err error
		switch {
		case isTID:
			tp, ok := p.(provider.TextureIDProvider)
			if !ok {
				return nil, errSkip
			}
			sk, err = tp.FetchTextureID(ctx, tid)
		case isUUID:
			up, ok := p.(provider.UUIDProvider)
			if !ok {
				return nil, errSkip
			}
			sk, err = up.FetchUUID(ctx, id)
		default:
			sk, err = p.Fetch(ctx, player)
		}
		if err == nil && sk == nil {
			err = skin.ErrNotFound
		}
		if err != nil {
			return nil, err
		}
		sk.Source = p.Name()
		return sk, nil
	})
	if sk, ok := val.(*skin.Skin); ok && i >= 0 {
		return Result{Status: Found, Skin: sk}, unavailable
	}
	if unavailable {
		return Result{Status: Unavailable}, true
	}
	return Result{Status: NotFound}, false
}

func (s *Service) queryCape(ctx context.Context, player string, order []provider.Provider) (Result, bool) {
	if _, isTID := provider.ParseTextureID(player); isTID {
		return Result{Status: NotFound}, false
	}
	val, i, unavailable := s.race(ctx, order, func(ctx context.Context, p provider.Provider) (any, error) {
		cp, ok := p.(provider.CapeProvider)
		if !ok {
			return nil, errSkip
		}
		b, err := cp.FetchCape(ctx, player)
		if err != nil {
			return nil, err
		}
		return b, nil
	})
	if b, ok := val.([]byte); ok && i >= 0 {
		return Result{Status: Found, Cape: b}, unavailable
	}
	if unavailable {
		return Result{Status: Unavailable}, true
	}
	return Result{Status: NotFound}, false
}
