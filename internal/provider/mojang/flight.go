package mojang

import (
	"context"
	"sync"
)

type flight struct {
	done    chan struct{}
	val     any
	err     error
	waiters int
	cancel  context.CancelFunc
}

// flights runs one function per key at a time; concurrent callers share its result.
// The function is not tied to any single caller's context, so one caller giving up doesn't
// fail the others, but it is cancelled once every caller has given up.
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
		fctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
		f = &flight{done: make(chan struct{}), cancel: cancel}
		g.m[key] = f
		go func() {
			f.val, f.err = fn(fctx)
			cancel()
			g.mu.Lock()
			if g.m[key] == f {
				delete(g.m, key)
			}
			g.mu.Unlock()
			close(f.done)
		}()
	}
	f.waiters++
	g.mu.Unlock()
	select {
	case <-f.done:
		return f.val, f.err
	case <-ctx.Done():
		g.mu.Lock()
		f.waiters--
		if f.waiters == 0 {
			f.cancel()
			if g.m[key] == f {
				delete(g.m, key) // a new caller starts fresh instead of joining a cancelled call
			}
		}
		g.mu.Unlock()
		return nil, ctx.Err()
	}
}
