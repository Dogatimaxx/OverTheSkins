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
	"sync/atomic"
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

	swr bool // a healthy hit that may be served stale while a refresh runs
}

const (
	hitTTL         = 10 * time.Minute
	missTTL        = 2 * time.Minute
	unavailableTTL = 20 * time.Second // short: an outage should be retried soon, but not by every request
	lookupTimeout  = 25 * time.Second
	// DefaultStagger is how long a provider gets before the next one is also asked.
	DefaultStagger = 300 * time.Millisecond
	// staleFor is how long past its TTL a healthy result may still be served while it is refreshed in the background.
	staleFor = time.Hour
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
	adaptive bool
	hot      sync.Map // key -> *hotKey: lookups worth refreshing before they expire
	hotN     atomic.Int32
}

// hotKey tracks how popular a cache key is so it can be refreshed ahead of expiry.
type hotKey struct {
	q     func(context.Context) (Result, bool)
	hits  atomic.Int32 // hits since the last prewarm pass
	score int32        // decayed hit count, owned by the prewarm pass
	idle  int          // passes without a hit
}

const (
	maxHot        = 5000
	prewarmScore  = 3                // hits (decayed) before a key is refreshed ahead of time
	prewarmWindow = 45 * time.Second // refresh keys that expire within this
	hotIdlePasses = 40               // forget a key after this many passes without a hit
)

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
	rc := cache.New[Result](20000, nil)
	rc.SetGrace(staleFor)
	return &Service{order: order, cache: rc, inflight: map[string]*call{}, steve: steve, stagger: DefaultStagger}, nil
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

// SetAdaptive sizes each provider's head start from its observed latency instead of the fixed
// stagger: about 1.25x its smoothed response time, between a sixth of the stagger and twice it.
func (s *Service) SetAdaptive(on bool) { s.adaptive = on }

// wait is how long provider p gets before the next one is asked too.
func (s *Service) wait(p provider.Provider) time.Duration {
	if !s.adaptive {
		return s.stagger
	}
	lat, ok := metrics.Latency(p.Name())
	if !ok {
		return s.stagger
	}
	return min(max(lat*5/4, s.stagger/6), s.stagger*2)
}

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
	r, fresh, ok := s.cache.GetStale(key)
	if ok {
		if h, found := s.hot.Load(key); found {
			h.(*hotKey).hits.Add(1)
		}
	}
	if ok && fresh {
		metrics.Inc("cache_hits_total")
		return r
	}
	if ok && r.swr {
		// Expired but healthy: answer now, refresh in the background for the next caller.
		metrics.Inc("stale_while_revalidate_total")
		s.start(key, q, &r)
		return r
	}
	c := s.start(key, q, nil)
	select {
	case <-c.done:
		return c.res
	case <-ctx.Done():
		return Result{Status: Unavailable}
	}
}

// start joins the running lookup for key or begins one. prev is the stale result to fall back on.
func (s *Service) start(key string, q func(context.Context) (Result, bool), prev *Result) *call {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c, running := s.inflight[key]; running {
		return c
	}
	c := &call{done: make(chan struct{})}
	s.inflight[key] = c
	if _, known := s.hot.Load(key); !known && s.hotN.Load() < maxHot {
		s.hot.Store(key, &hotKey{q: q})
		s.hotN.Add(1)
	}
	// Not tied to any caller's context, so one client hanging up doesn't fail the others.
	go s.run(key, c, q, prev)
	return c
}

func (s *Service) run(key string, c *call, q func(context.Context) (Result, bool), prev *Result) {
	ctx, cancel := context.WithTimeout(context.Background(), lookupTimeout)
	defer cancel()

	stale := prev
	var res Result
	var degraded, fromDisk bool
	if r, age, ok := s.diskGet(key); ok {
		if (r.Status == Found && age < hitTTL) || (r.Status == NotFound && age < missTTL) {
			res, fromDisk = r, true
			metrics.Inc("disk_cache_hits_total")
		} else if r.Status == Found && stale == nil {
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
	res.swr = res.Status == Found && ttl == hitTTL
	s.cache.Set(key, res, ttl)
	c.res = res
	s.mu.Lock()
	delete(s.inflight, key)
	s.mu.Unlock()
	close(c.done)
}

// Peek returns the skin currently cached for a lookup (fresh or stale) without any network use.
func (s *Service) Peek(player, priority string) (*skin.Skin, bool) {
	order := s.orderOrDefault(priority)
	if id, isUUID := provider.ParseUUID(player); isUUID {
		player = id
	}
	r, _, ok := s.cache.GetStale(strings.ToLower(player) + ":" + orderKey(order))
	if !ok || r.Status != Found || r.Skin == nil {
		return nil, false
	}
	return r.Skin, true
}

// StartPrewarm refreshes popular lookups shortly before they expire, so the next request
// after expiry is still a cache hit. It stops when ctx ends.
func (s *Service) StartPrewarm(ctx context.Context, every time.Duration) {
	go func() {
		t := time.NewTicker(every)
		defer t.Stop()
		for {
			select {
			case <-t.C:
				s.prewarm(time.Now())
			case <-ctx.Done():
				return
			}
		}
	}()
}

func (s *Service) prewarm(now time.Time) {
	s.hot.Range(func(k, v any) bool {
		key, h := k.(string), v.(*hotKey)
		n := h.hits.Swap(0)
		h.score = h.score/2 + n
		if n == 0 {
			h.idle++
		} else {
			h.idle = 0
		}
		if h.idle >= hotIdlePasses {
			s.hot.Delete(key)
			s.hotN.Add(-1)
			return true
		}
		exp, ok := s.cache.Expiry(key)
		if ok && h.score >= prewarmScore && exp.Sub(now) < prewarmWindow {
			metrics.Inc("prewarm_refreshes_total")
			s.start(key, h.q, nil)
		}
		return true
	})
}

// ---- disk persistence ----

// Disk entries are binary: magic 'B', status, flags (1 = slim), source length, source, raw PNG.
// Entries from older versions are JSON (first byte '{') and are still read.
const diskMagic = 'B'

type diskEntry struct {
	Status Status `json:"s"`
	Slim   bool   `json:"m,omitempty"`
	Source string `json:"p,omitempty"`
	PNG    []byte `json:"d,omitempty"`
}

func encodeDisk(e diskEntry) []byte {
	src := e.Source
	if len(src) > 255 {
		src = src[:255]
	}
	out := make([]byte, 0, 4+len(src)+len(e.PNG))
	flags := byte(0)
	if e.Slim {
		flags = 1
	}
	out = append(out, diskMagic, byte(e.Status), flags, byte(len(src)))
	out = append(out, src...)
	return append(out, e.PNG...)
}

func decodeDisk(data []byte) (diskEntry, bool) {
	if len(data) > 0 && data[0] == '{' {
		var e diskEntry
		return e, json.Unmarshal(data, &e) == nil
	}
	if len(data) < 4 || data[0] != diskMagic || len(data) < 4+int(data[3]) {
		return diskEntry{}, false
	}
	n := int(data[3])
	return diskEntry{Status: Status(data[1]), Slim: data[2]&1 != 0, Source: string(data[4 : 4+n]), PNG: data[4+n:]}, true
}

func (s *Service) diskGet(key string) (Result, time.Duration, bool) {
	if s.disk == nil {
		return Result{}, 0, false
	}
	data, stored, ok := s.disk.Get(key)
	if !ok {
		return Result{}, 0, false
	}
	e, ok := decodeDisk(data)
	if !ok {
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
	if err := s.disk.Set(key, encodeDisk(e)); err != nil {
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
func race[T any](ctx context.Context, s *Service, order []provider.Provider, call func(context.Context, provider.Provider) (T, error)) (val T, idx int, unavailable bool) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	n := len(order)
	type res struct {
		val T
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
				if w := s.wait(order[i-1]); w > 0 {
					t := time.NewTimer(w)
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
			var zero T
			return zero, -1, true
		}
		if r.err == nil {
			return r.val, i, unavailable
		}
		if r.err != nil && !errors.Is(r.err, skin.ErrNotFound) && !errors.Is(r.err, errSkip) {
			unavailable = true
		}
	}
	var zero T
	return zero, -1, unavailable
}

func (s *Service) query(ctx context.Context, player string, order []provider.Provider) (Result, bool) {
	id, isUUID := provider.ParseUUID(player)
	tid, isTID := provider.ParseTextureID(player)
	sk, i, unavailable := race(ctx, s, order, func(ctx context.Context, p provider.Provider) (*skin.Skin, error) {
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
	if i >= 0 {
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
	b, i, unavailable := race(ctx, s, order, func(ctx context.Context, p provider.Provider) ([]byte, error) {
		cp, ok := p.(provider.CapeProvider)
		if !ok {
			return nil, errSkip
		}
		b, err := cp.FetchCape(ctx, player)
		if err == nil && len(b) == 0 {
			err = skin.ErrNotFound
		}
		return b, err
	})
	if i >= 0 {
		return Result{Status: Found, Cape: b}, unavailable
	}
	if unavailable {
		return Result{Status: Unavailable}, true
	}
	return Result{Status: NotFound}, false
}
