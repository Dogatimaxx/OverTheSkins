package mojang

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestFlightsShareOneCall(t *testing.T) {
	var g flights
	var n atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, err := g.do(context.Background(), "k", func(context.Context) (any, error) {
				n.Add(1)
				time.Sleep(50 * time.Millisecond)
				return 7, nil
			})
			if err != nil || v.(int) != 7 {
				t.Errorf("got %v %v", v, err)
			}
		}()
	}
	wg.Wait()
	if n.Load() != 1 {
		t.Fatalf("fn ran %d times, want 1", n.Load())
	}
}

func TestFlightsCallerCanLeave(t *testing.T) {
	var g flights
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	if _, err := g.do(ctx, "k", func(context.Context) (any, error) { time.Sleep(100 * time.Millisecond); return 1, nil }); err == nil {
		t.Fatal("caller should stop waiting when its context ends")
	}
}

func TestFlightsCancelledWhenAllCallersLeave(t *testing.T) {
	var g flights
	cancelled := make(chan struct{})
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		g.do(ctx, "k", func(c context.Context) (any, error) {
			<-c.Done()
			close(cancelled)
			return nil, c.Err()
		})
	}()
	time.Sleep(20 * time.Millisecond)
	cancel()
	select {
	case <-cancelled:
	case <-time.After(time.Second):
		t.Fatal("upstream call kept running after its only caller left")
	}
}
