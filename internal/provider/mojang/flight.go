package mojang

import (
	"context"
	"sync"
)

type flight struct {
	done chan struct{}
	val  any
	err  error
}

// flights runs one function per key at a time; concurrent callers share its result.
// The function runs on its own context so one caller giving up doesn't fail the others
// (each caller still stops waiting when its own ctx ends).
type flights struct {
	mu sync.Mutex
	m  map[string]*flight
}

func (g *flights) do(ctx context.Context, key string, fn func(context.Context) (any, error)) (any, error) {
	g.mu.Lock()
	if g.m == nil {
		g.m = map[string]*flight{}
	}
	f, ok := g.m[key]
	if !ok {
		f = &flight{done: make(chan struct{})}
		g.m[key] = f
		go func() {
			f.val, f.err = fn(context.WithoutCancel(ctx))
			g.mu.Lock()
			delete(g.m, key)
			g.mu.Unlock()
			close(f.done)
		}()
	}
	g.mu.Unlock()
	select {
	case <-f.done:
		return f.val, f.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
