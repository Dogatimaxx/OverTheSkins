package service

import (
	"context"
	"testing"
	"time"

	"github.com/overtheskins/overtheskins/internal/metrics"
)

func TestDiskCodecRoundTripAndLegacyJSON(t *testing.T) {
	in := diskEntry{Status: Found, Slim: true, Source: "mojang", PNG: []byte{1, 2, 3}}
	out, ok := decodeDisk(encodeDisk(in))
	if !ok || out.Slim != true || out.Source != "mojang" || string(out.PNG) != "\x01\x02\x03" || out.Status != Found {
		t.Fatalf("round trip: %+v %v", out, ok)
	}
	old, ok := decodeDisk([]byte(`{"s":0,"m":true,"p":"elyby","d":"AQID"}`))
	if !ok || old.Source != "elyby" || !old.Slim || len(old.PNG) != 3 {
		t.Fatalf("legacy json: %+v %v", old, ok)
	}
	if _, ok := decodeDisk([]byte("B")); ok {
		t.Fatal("truncated entry must be rejected")
	}
}

func TestStaleServedWhileRefreshing(t *testing.T) {
	p := &fakeProv{name: "swr-a", id: 31}
	s := newSvc(t, 0, p)
	ctx := context.Background()
	if r := s.Lookup(ctx, "bob", ""); r.Status != Found {
		t.Fatal("first lookup should find")
	}
	// Expire the entry in place: re-set with a TTL already past but inside the grace window.
	key := "bob:" + orderKey(s.order)
	r, _, _ := s.cache.GetStale(key)
	s.cache.Set(key, r, -time.Second)
	start := time.Now()
	p.delay = 300 * time.Millisecond
	got := s.Lookup(ctx, "bob", "")
	if got.Status != Found || time.Since(start) > 100*time.Millisecond {
		t.Fatalf("stale answer should be immediate, took %v", time.Since(start))
	}
	time.Sleep(500 * time.Millisecond)
	if p.calls.Load() != 2 {
		t.Fatalf("expected one background refresh, provider calls = %d", p.calls.Load())
	}
	if _, fresh, _ := s.cache.GetStale(key); !fresh {
		t.Fatal("refresh should have repopulated the cache")
	}
}

func TestStaleKeptWhenRefreshFails(t *testing.T) {
	p := &fakeProv{name: "swr-b", id: 32}
	s := newSvc(t, 0, p)
	ctx := context.Background()
	s.Lookup(ctx, "eve", "")
	key := "eve:" + orderKey(s.order)
	r, _, _ := s.cache.GetStale(key)
	s.cache.Set(key, r, -time.Second)
	p.fail.Store(true)
	if got := s.Lookup(ctx, "eve", ""); got.Status != Found {
		t.Fatal("stale hit expected")
	}
	time.Sleep(100 * time.Millisecond)
	if got := s.Lookup(ctx, "eve", ""); got.Status != Found {
		t.Fatalf("an outage during refresh must not replace the skin with an error, got %v", got.Status)
	}
}

func TestAdaptiveWait(t *testing.T) {
	p := &fakeProv{name: "ad-a", id: 33}
	s := newSvc(t, 300*time.Millisecond, p)
	if s.wait(p) != 300*time.Millisecond {
		t.Fatal("fixed stagger when adaptive is off")
	}
	s.SetAdaptive(true)
	if s.wait(p) != 300*time.Millisecond {
		t.Fatal("no data yet: fall back to the fixed stagger")
	}
	metrics.Observe("ad-a", metrics.Found, 80*time.Millisecond, nil)
	if w := s.wait(p); w != 100*time.Millisecond {
		t.Fatalf("want 1.25x latency = 100ms, got %v", w)
	}
	metrics.Observe("ad-b", metrics.Found, 10*time.Second, nil)
	q := &fakeProv{name: "ad-b", id: 34}
	if w := s.wait(q); w != 600*time.Millisecond {
		t.Fatalf("want cap of 2x stagger, got %v", w)
	}
}

func BenchmarkLookupHit(b *testing.B) {
	p := &fakeProv{name: "bench-hit", id: 35}
	provider := newSvcB(b, p)
	ctx := context.Background()
	provider.Lookup(ctx, "alice", "")
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			provider.Lookup(ctx, "alice", "")
		}
	})
}

func BenchmarkLookupMissCoalesced(b *testing.B) {
	p := &fakeProv{name: "bench-miss", id: 36, delay: time.Millisecond}
	s := newSvcB(b, p)
	ctx := context.Background()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			s.Lookup(ctx, "bob", "")
		}
	})
}

func newSvcB(b *testing.B, p *fakeProv) *Service {
	b.Helper()
	s, err := newSvcErr(0, p)
	if err != nil {
		b.Fatal(err)
	}
	return s
}

func TestPrewarmRefreshesHotKeyBeforeExpiry(t *testing.T) {
	p := &fakeProv{name: "pw-a", id: 37}
	s := newSvc(t, 0, p)
	ctx := context.Background()
	s.Lookup(ctx, "hot", "")
	for i := 0; i < 5; i++ {
		s.Lookup(ctx, "hot", "") // hits make it popular
	}
	key := "hot:" + orderKey(s.order)
	r, _, _ := s.cache.GetStale(key)
	s.cache.Set(key, r, 10*time.Second) // about to expire
	s.prewarm(time.Now())
	time.Sleep(100 * time.Millisecond)
	if p.calls.Load() != 2 {
		t.Fatalf("hot key should be refreshed ahead of expiry, provider calls = %d", p.calls.Load())
	}
	if exp, _ := s.cache.Expiry(key); time.Until(exp) < 5*time.Minute {
		t.Fatalf("refresh should have extended the entry, expires in %v", time.Until(exp))
	}
}

func TestPrewarmLeavesColdKeysAlone(t *testing.T) {
	p := &fakeProv{name: "pw-b", id: 38}
	s := newSvc(t, 0, p)
	s.Lookup(context.Background(), "cold", "")
	key := "cold:" + orderKey(s.order)
	r, _, _ := s.cache.GetStale(key)
	s.cache.Set(key, r, 10*time.Second)
	s.prewarm(time.Now())
	time.Sleep(50 * time.Millisecond)
	if p.calls.Load() != 1 {
		t.Fatalf("a key nobody asked for again must not be refreshed, calls = %d", p.calls.Load())
	}
}

func TestPeek(t *testing.T) {
	p := &fakeProv{name: "pk-a", id: 39}
	s := newSvc(t, 0, p)
	if _, ok := s.Peek("zed", ""); ok {
		t.Fatal("nothing cached yet")
	}
	s.Lookup(context.Background(), "zed", "")
	if sk, ok := s.Peek("Zed", ""); !ok || sk == nil {
		t.Fatal("peek should see the cached skin, case-insensitively")
	}
}
