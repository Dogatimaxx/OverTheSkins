// Package metrics keeps per-provider counters and renders them in the Prometheus
// text format, without any dependency.
package metrics

import (
	"fmt"
	"io"
	"sort"
	"sync"
	"time"
)

type Outcome int

const (
	Found Outcome = iota
	NotFound
	Failed
)

// Provider is a snapshot of one provider's counters.
type Provider struct {
	Name        string  `json:"name"`
	Found       uint64  `json:"found"`
	NotFound    uint64  `json:"notFound"`
	Failed      uint64  `json:"failed"`
	AvgMillis   float64 `json:"avgMillis"`
	LastSuccess string  `json:"lastSuccess,omitempty"`
	LastError   string  `json:"lastError,omitempty"`
	LastErrText string  `json:"lastErrorText,omitempty"`
}

type provStats struct {
	found, notFound, failed uint64
	totalDur                time.Duration
	calls                   uint64
	lastOK, lastErr         time.Time
	lastErrText             string
	ewma                    time.Duration // smoothed latency of calls that got an answer
}

var (
	mu     sync.Mutex
	provs  = map[string]*provStats{}
	counts = map[string]uint64{}
)

// Observe records one provider call.
func Observe(name string, o Outcome, d time.Duration, err error) {
	mu.Lock()
	defer mu.Unlock()
	p := provs[name]
	if p == nil {
		p = &provStats{}
		provs[name] = p
	}
	p.calls++
	p.totalDur += d
	if o != Failed {
		if p.ewma == 0 {
			p.ewma = d
		} else {
			p.ewma += (d - p.ewma) / 8
		}
	}
	switch o {
	case Found:
		p.found++
		p.lastOK = time.Now()
	case NotFound:
		p.notFound++
		p.lastOK = time.Now() // the source answered
	default:
		p.failed++
		p.lastErr = time.Now()
		if err != nil {
			p.lastErrText = err.Error()
		}
	}
}

func stamp(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

// Latency is the smoothed response time of a provider's answered calls (found or not found).
func Latency(name string) (time.Duration, bool) {
	mu.Lock()
	defer mu.Unlock()
	if p := provs[name]; p != nil && p.ewma > 0 {
		return p.ewma, true
	}
	return 0, false
}

// Inc bumps a named counter (e.g. cache hits).
func Inc(name string) {
	mu.Lock()
	counts[name]++
	mu.Unlock()
}

// Providers returns a snapshot sorted by name.
func Providers() []Provider {
	mu.Lock()
	defer mu.Unlock()
	out := make([]Provider, 0, len(provs))
	for n, p := range provs {
		avg := 0.0
		if p.calls > 0 {
			avg = float64(p.totalDur.Milliseconds()) / float64(p.calls)
		}
		out = append(out, Provider{Name: n, Found: p.found, NotFound: p.notFound, Failed: p.failed,
			AvgMillis: avg, LastSuccess: stamp(p.lastOK), LastError: stamp(p.lastErr), LastErrText: p.lastErrText})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Write renders the Prometheus exposition format.
func Write(w io.Writer) {
	ps := Providers()
	fmt.Fprintln(w, "# TYPE overtheskins_provider_requests_total counter")
	for _, p := range ps {
		fmt.Fprintf(w, "overtheskins_provider_requests_total{provider=%q,result=\"found\"} %d\n", p.Name, p.Found)
		fmt.Fprintf(w, "overtheskins_provider_requests_total{provider=%q,result=\"not_found\"} %d\n", p.Name, p.NotFound)
		fmt.Fprintf(w, "overtheskins_provider_requests_total{provider=%q,result=\"error\"} %d\n", p.Name, p.Failed)
	}
	fmt.Fprintln(w, "# TYPE overtheskins_provider_latency_milliseconds_avg gauge")
	for _, p := range ps {
		fmt.Fprintf(w, "overtheskins_provider_latency_milliseconds_avg{provider=%q} %g\n", p.Name, p.AvgMillis)
	}
	mu.Lock()
	names := make([]string, 0, len(counts))
	for n := range counts {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		fmt.Fprintf(w, "# TYPE overtheskins_%s counter\novertheskins_%s %d\n", n, n, counts[n])
	}
	mu.Unlock()
}
