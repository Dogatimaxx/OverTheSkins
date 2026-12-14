// Package httpx is the shared HTTP client for providers: timeouts, size caps,
// one retry on transient failures, and a small circuit breaker.
package httpx

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/overtheskins/overtheskins/internal/skin"
)

const UserAgent = "OverTheSkins/1.0"

type Client struct {
	name    string
	http    *http.Client
	ua      string
	mu      sync.Mutex
	fails   int
	openTil time.Time
}

func New(name string, timeout time.Duration, userAgent string) *Client {
	if userAgent == "" {
		userAgent = UserAgent
	}
	return &Client{name: name, http: &http.Client{Timeout: timeout, Transport: transport}, ua: userAgent}
}

// transport is shared by all providers. The default keeps only 2 idle connections per host,
// so bursts of lookups to one source re-dial and redo TLS handshakes over and over.
var transport = func() *http.Transport {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.MaxIdleConns = 512
	t.MaxIdleConnsPerHost = 64
	t.IdleConnTimeout = 90 * time.Second
	t.ForceAttemptHTTP2 = true
	return t
}()

// pause waits d, returning early (false) when ctx ends.
func pause(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-ctx.Done():
		return false
	}
}

func (c *Client) allowed() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return time.Now().After(c.openTil)
}

func (c *Client) record(ok bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if ok {
		c.fails = 0
		return
	}
	if c.fails++; c.fails >= 5 {
		c.openTil = time.Now().Add(30 * time.Second)
		c.fails = 0
	}
}

func unavailable(name, why string) error {
	return fmt.Errorf("%w: %s %s", skin.ErrUnavailable, name, why)
}

// Get performs a GET. The caller must close the body. 429 and 5xx become ErrUnavailable;
// 404 and 204 become ErrNotFound; any other non-2xx is ErrNotFound too.
func (c *Client) Get(ctx context.Context, url string) (*http.Response, error) {
	if !c.allowed() {
		return nil, unavailable(c.name, "circuit open")
	}
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", c.ua)
		resp, err := c.http.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			lastErr = unavailable(c.name, err.Error())
			if !pause(ctx, 200*time.Millisecond) {
				return nil, ctx.Err()
			}
			continue
		}
		switch {
		case resp.StatusCode == http.StatusTooManyRequests:
			resp.Body.Close()
			c.record(false)
			return nil, unavailable(c.name, "answered 429")
		case resp.StatusCode >= 500:
			resp.Body.Close()
			lastErr = unavailable(c.name, fmt.Sprintf("answered %d", resp.StatusCode))
			if !pause(ctx, 200*time.Millisecond) {
				return nil, ctx.Err()
			}
			continue
		case resp.StatusCode == http.StatusNoContent || resp.StatusCode >= 300:
			resp.Body.Close()
			c.record(true)
			return nil, skin.ErrNotFound
		}
		c.record(true)
		return resp, nil
	}
	c.record(false)
	return nil, lastErr
}

// GetBytes fetches a body capped at limit bytes.
func (c *Client) GetBytes(ctx context.Context, url string, limit int64) ([]byte, error) {
	resp, err := c.Get(ctx, url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, unavailable(c.name, err.Error())
	}
	if int64(len(b)) > limit {
		return nil, errors.New("response too large")
	}
	return b, nil
}

// Texture downloads and validates a skin PNG. A bad texture means "no skin" from this source.
func (c *Client) Texture(ctx context.Context, url string, slim bool) (*skin.Skin, error) {
	b, err := c.GetBytes(ctx, url, skin.MaxBytes)
	if err != nil {
		if errors.Is(err, skin.ErrUnavailable) || errors.Is(err, skin.ErrNotFound) {
			return nil, err
		}
		return nil, skin.ErrNotFound
	}
	s, err := skin.Decode(b, slim)
	if err != nil {
		return nil, skin.ErrNotFound
	}
	return s, nil
}

// Do sends a prepared request (e.g. POST) with the same retry, breaker and
// error mapping as Get, and returns the body capped at limit bytes.
func (c *Client) Do(req *http.Request, limit int64) ([]byte, error) {
	if !c.allowed() {
		return nil, unavailable(c.name, "circuit open")
	}
	req.Header.Set("User-Agent", c.ua)
	resp, err := c.http.Do(req)
	if err != nil {
		if req.Context().Err() != nil {
			return nil, req.Context().Err()
		}
		c.record(false)
		return nil, unavailable(c.name, err.Error())
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500:
		c.record(false)
		return nil, unavailable(c.name, fmt.Sprintf("answered %d", resp.StatusCode))
	case resp.StatusCode >= 300 || resp.StatusCode == http.StatusNoContent:
		c.record(true)
		return nil, skin.ErrNotFound
	}
	c.record(true)
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, unavailable(c.name, err.Error())
	}
	if int64(len(b)) > limit {
		return nil, errors.New("response too large")
	}
	return b, nil
}

// Cape downloads a cape PNG (64x32 or a multiple, or the 22x17 legacy layout) and
// returns it unchanged. A bad texture means "no cape".
func (c *Client) Cape(ctx context.Context, url string) ([]byte, error) {
	b, err := c.GetBytes(ctx, url, skin.MaxBytes)
	if err != nil {
		if errors.Is(err, skin.ErrUnavailable) || errors.Is(err, skin.ErrNotFound) {
			return nil, err
		}
		return nil, skin.ErrNotFound
	}
	if !skin.ValidCape(b) {
		return nil, skin.ErrNotFound
	}
	return b, nil
}
