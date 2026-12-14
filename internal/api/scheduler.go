package api

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
)

var errBusy = errors.New("render queue full")

type renderCall struct {
	done chan struct{}
	png  []byte
	err  error
}

// scheduler bounds concurrent CPU-heavy renders, caps the waiting queue, and coalesces identical renders.
type scheduler struct {
	sem      chan struct{}
	maxQueue int32
	waiting  atomic.Int32
	mu       sync.Mutex
	inflight map[string]*renderCall
}

func newScheduler(concurrency, maxQueue int) *scheduler {
	return &scheduler{sem: make(chan struct{}, concurrency), maxQueue: int32(maxQueue), inflight: map[string]*renderCall{}}
}

func (s *scheduler) run(ctx context.Context, key string, fn func() ([]byte, error)) ([]byte, error) {
	s.mu.Lock()
	if c, ok := s.inflight[key]; ok {
		s.mu.Unlock()
		select {
		case <-c.done:
			return c.png, c.err
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	c := &renderCall{done: make(chan struct{})}
	s.inflight[key] = c
	s.mu.Unlock()

	finish := func() {
		s.mu.Lock()
		delete(s.inflight, key)
		s.mu.Unlock()
		close(c.done)
	}

	if s.waiting.Add(1) > s.maxQueue {
		s.waiting.Add(-1)
		c.err = errBusy
		finish()
		return nil, c.err
	}
	select {
	case s.sem <- struct{}{}:
		s.waiting.Add(-1)
	case <-ctx.Done():
		s.waiting.Add(-1)
		c.err = ctx.Err()
		finish()
		return nil, c.err
	}
	func() {
		defer func() {
			<-s.sem
			if r := recover(); r != nil {
				c.err = errors.New("render panic")
			}
		}()
		c.png, c.err = fn()
	}()
	finish()
	return c.png, c.err
}
