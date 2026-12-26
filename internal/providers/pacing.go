package providers

import (
	"fmt"
	"net/http"
	"strconv"
	"sync"
	"time"
)

// Keep separate upstream clocks. A refusal from one host must not delay
// the score feed or another news publisher.
type sourceTransport struct {
	base    http.RoundTripper
	gap     time.Duration
	mu      sync.Mutex
	pending map[string]time.Time
	pause   map[string]time.Time
}

func paced(base http.RoundTripper, gap time.Duration) *sourceTransport {
	return &sourceTransport{base: base, gap: gap, pending: map[string]time.Time{}, pause: map[string]time.Time{}}
}

func (p *sourceTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	host := req.URL.Hostname()
	p.mu.Lock()
	now := time.Now()
	if until := p.pause[host]; until.After(now) {
		p.mu.Unlock()
		return nil, fmt.Errorf("上游暂停至 %s", until.Format(time.RFC3339))
	}
	start := p.pending[host]
	if start.Before(now) {
		start = now
	}
	p.pending[host] = start.Add(p.gap)
	p.mu.Unlock()
	if wait := time.Until(start); wait > 0 {
		select {
		case <-req.Context().Done():
			return nil, req.Context().Err()
		case <-time.After(wait):
		}
		p.mu.Lock()
		until := p.pause[host]
		p.mu.Unlock()
		if time.Now().Before(until) {
			return nil, fmt.Errorf("上游暂停至 %s", until.Format(time.RFC3339))
		}
	}
	base := p.base
	if base == nil {
		base = http.DefaultTransport
	}
	resp, err := base.RoundTrip(req)
	until := resumeAt(time.Now(), resp, err)
	if !until.IsZero() {
		p.mu.Lock()
		if until.After(p.pause[host]) {
			p.pause[host] = until
		}
		p.mu.Unlock()
	}
	return resp, err
}

func resumeAt(now time.Time, resp *http.Response, err error) time.Time {
	if err != nil {
		return now.Add(time.Minute)
	}
	var delay time.Duration
	switch {
	case resp.StatusCode == 403 || resp.StatusCode == 567:
		delay = time.Hour
	case resp.StatusCode == 429:
		delay = 15 * time.Minute
	case resp.StatusCode >= 500:
		delay = 2 * time.Minute
	}
	if raw := resp.Header.Get("Retry-After"); raw != "" {
		if seconds, err := strconv.Atoi(raw); err == nil {
			delay = max(delay, time.Duration(seconds)*time.Second)
		} else if at, err := http.ParseTime(raw); err == nil {
			delay = max(delay, at.Sub(now))
		}
	}
	if resp.Header.Get("X-RateLimit-Requests-Remaining") != "" {
		if resp.Header.Get("X-RateLimit-Remaining") == "0" {
			delay = max(delay, time.Minute)
		}
		// Use the actual daily balance. Pace the remaining calls through UTC midnight
		// if less than two requests per hour remain.
		if left, err := strconv.Atoi(resp.Header.Get("X-RateLimit-Requests-Remaining")); err == nil && left >= 0 {
			remaining := now.UTC().Truncate(24 * time.Hour).Add(24 * time.Hour).Sub(now)
			if left <= 1 {
				delay = max(delay, remaining)
			} else if float64(left) < 2*remaining.Hours() {
				delay = max(delay, remaining/time.Duration(left))
			}
		}
	}
	if delay <= 0 {
		return time.Time{}
	}
	return now.Add(delay)
}
