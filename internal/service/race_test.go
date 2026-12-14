package service

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/overtheskins/overtheskins/internal/assets"
	"github.com/overtheskins/overtheskins/internal/diskcache"
	"github.com/overtheskins/overtheskins/internal/provider"
	"github.com/overtheskins/overtheskins/internal/skin"
)

// fakeProv answers after delay with err or a skin. Registered once per test under a unique name.
type fakeProv struct {
	name  string
	id    int
	delay time.Duration
	err   error
	cape  []byte
	calls atomic.Int32
	fail  atomic.Bool // when set, answers with an outage
}

func (f *fakeProv) Name() string { return f.name }
func (f *fakeProv) ID() int      { return f.id }
func (f *fakeProv) Fetch(ctx context.Context, _ string) (*skin.Skin, error) {
	f.calls.Add(1)
	select {
	case <-time.After(f.delay):
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if f.fail.Load() {
		return nil, skin.ErrUnavailable
	}
	if f.err != nil {
		return nil, f.err
	}
	return skin.Decode(assets.Steve, false)
}
func (f *fakeProv) FetchCape(context.Context, string) ([]byte, error) {
	if f.cape == nil {
		return nil, skin.ErrNotFound
	}
	return f.cape, nil
}

func newSvcErr(stagger time.Duration, ps ...*fakeProv) (*Service, error) {
	var names []string
	for _, p := range ps {
		provider.Register(p)
		names = append(names, p.name)
	}
	s, err := New(names)
	if err != nil {
		return nil, err
	}
	s.SetStagger(stagger)
	return s, nil
}

func newSvc(t *testing.T, stagger time.Duration, ps ...*fakeProv) *Service {
	t.Helper()
	s, err := newSvcErr(stagger, ps...)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestPriorityWinsOverSpeed(t *testing.T) {
	slowFirst := &fakeProv{name: "t1-slow", id: 11, delay: 150 * time.Millisecond}
	fastSecond := &fakeProv{name: "t1-fast", id: 12}
	s := newSvc(t, 20*time.Millisecond, slowFirst, fastSecond)
	r := s.Lookup(context.Background(), "alice", "")
	if r.Status != Found || r.Skin.Source != "t1-slow" {
		t.Fatalf("the first provider in order must win even when slower, got %v %+v", r.Status, r.Skin)
	}
}

func TestMissStartsNextProviderAtOnce(t *testing.T) {
	miss := &fakeProv{name: "t2-miss", id: 21, err: skin.ErrNotFound}
	hit := &fakeProv{name: "t2-hit", id: 22}
	s := newSvc(t, 5*time.Second, miss, hit) // the stagger must not be waited out
	start := time.Now()
	r := s.Lookup(context.Background(), "bob", "")
	if r.Status != Found || r.Skin.Source != "t2-hit" {
		t.Fatalf("got %v", r.Status)
	}
	if time.Since(start) > time.Second {
		t.Fatalf("a not-found answer should start the next provider immediately, took %v", time.Since(start))
	}
}

func TestStaggerAsksSlowProviderAndNextTogether(t *testing.T) {
	slow := &fakeProv{name: "t3-slow", id: 31, delay: 600 * time.Millisecond, err: skin.ErrNotFound}
	hit := &fakeProv{name: "t3-hit", id: 32}
	s := newSvc(t, 30*time.Millisecond, slow, hit)
	s.Lookup(context.Background(), "carol", "")
	if hit.calls.Load() != 1 {
		t.Fatalf("second provider should have been asked after the stagger")
	}
}

func TestAllMissIsNotFound_OutageIsUnavailable(t *testing.T) {
	a := &fakeProv{name: "t4-a", id: 41, err: skin.ErrNotFound}
	b := &fakeProv{name: "t4-b", id: 42, err: skin.ErrNotFound}
	s := newSvc(t, 0, a, b)
	if r := s.Lookup(context.Background(), "dave", ""); r.Status != NotFound {
		t.Fatalf("want NotFound, got %v", r.Status)
	}
	b.err = errors.New("boom")
	if r := s.Lookup(context.Background(), "erin", ""); r.Status != Unavailable {
		t.Fatalf("want Unavailable, got %v", r.Status)
	}
}

func TestCapeLookup(t *testing.T) {
	with := &fakeProv{name: "t5-cape", id: 51, cape: []byte("PNG")}
	without := &fakeProv{name: "t5-none", id: 52}
	s := newSvc(t, 0, without, with)
	r := s.LookupCape(context.Background(), "frank", "")
	if r.Status != Found || string(r.Cape) != "PNG" {
		t.Fatalf("cape: %+v", r)
	}
	if r := s.LookupCape(context.Background(), "tid:5", ""); r.Status != NotFound {
		t.Fatalf("tid has no cape, got %v", r.Status)
	}
}

func TestDiskCacheSurvivesRestartAndServesStale(t *testing.T) {
	dir := t.TempDir()
	disk, err := diskcache.Open(dir, 0)
	if err != nil {
		t.Fatal(err)
	}
	p := &fakeProv{name: "t6", id: 61}
	s := newSvc(t, 0, p)
	s.SetDisk(disk)
	if r := s.Lookup(context.Background(), "gina", ""); r.Status != Found {
		t.Fatal("first lookup")
	}
	if p.calls.Load() != 1 {
		t.Fatalf("calls = %d", p.calls.Load())
	}

	// A new service (a restart) answers from disk without asking the provider.
	s2 := newSvc(t, 0, p)
	s2.SetDisk(disk)
	r := s2.Lookup(context.Background(), "gina", "")
	if r.Status != Found || r.Skin.Source != "t6" || p.calls.Load() != 1 {
		t.Fatalf("restart: status=%v calls=%d", r.Status, p.calls.Load())
	}

	// An old entry plus a source outage still answers with the old skin.
	for _, key := range []string{"gina:61"} {
		data, _, _ := disk.Get(key)
		old := time.Now().Add(-2 * time.Hour)
		disk.Set(key, data)
		touch(t, dir, old)
	}
	p.fail.Store(true)
	s3 := newSvc(t, 0, p)
	s3.SetDisk(disk)
	if r := s3.Lookup(context.Background(), "gina", ""); r.Status != Found {
		t.Fatalf("stale copy should answer during an outage, got %v", r.Status)
	}
}
