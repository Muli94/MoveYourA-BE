// Package ratelimit holds the in-memory limiters that protect the shared routing quota.
// Counters live in memory, so the server must run as a single instance.
package ratelimit

import (
	"sync"
	"time"
)

// window is a sliding-window counter. Callers hold the lock that guards it.
type window struct {
	limit int
	span  time.Duration
	hits  []time.Time
}

func (w *window) prune(now time.Time) {
	cutoff := now.Add(-w.span)
	i := 0
	for i < len(w.hits) && !w.hits[i].After(cutoff) {
		i++
	}
	if i > 0 {
		w.hits = append(w.hits[:0], w.hits[i:]...)
	}
}

// wait reports how long until a slot frees up; zero when one is free now.
func (w *window) wait(now time.Time) time.Duration {
	w.prune(now)
	if len(w.hits) < w.limit {
		return 0
	}
	return w.hits[len(w.hits)-w.limit].Add(w.span).Sub(now)
}

func (w *window) record(now time.Time) {
	w.hits = append(w.hits, now)
}

// Reason says which limit denied a call.
type Reason int

// Reasons, from the shortest wait to the longest.
const (
	ReasonMinute Reason = iota + 1
	ReasonDay
	ReasonBreaker
)

// Denial is a refused call and how long until one would be allowed.
type Denial struct {
	Reason     Reason
	RetryAfter time.Duration
}

// Governor caps calls to the routing provider per minute and per rolling day,
// and stops them entirely for a cooldown after the provider reports the quota is spent.
type Governor struct {
	mu        sync.Mutex
	now       func() time.Time
	minute    window
	day       window
	cooldown  time.Duration
	openUntil time.Time
}

// NewGovernor returns a Governor with the given budgets. now is the clock; production passes time.Now.
func NewGovernor(perMinute, perDay int, cooldown time.Duration, now func() time.Time) *Governor {
	return &Governor{
		now:      now,
		minute:   window{limit: perMinute, span: time.Minute},
		day:      window{limit: perDay, span: 24 * time.Hour},
		cooldown: cooldown,
	}
}

// Acquire takes one upstream call from the budget. A denied call takes nothing.
func (g *Governor) Acquire() (Denial, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := g.now()
	if now.Before(g.openUntil) {
		return Denial{Reason: ReasonBreaker, RetryAfter: g.openUntil.Sub(now)}, false
	}
	if wait := g.day.wait(now); wait > 0 {
		return Denial{Reason: ReasonDay, RetryAfter: wait}, false
	}
	if wait := g.minute.wait(now); wait > 0 {
		return Denial{Reason: ReasonMinute, RetryAfter: wait}, false
	}
	g.day.record(now)
	g.minute.record(now)
	return Denial{}, true
}

// Trip stops all upstream calls for the cooldown.
func (g *Governor) Trip() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.openUntil = g.now().Add(g.cooldown)
}

// ClientLimiter caps requests per client key within a sliding window.
type ClientLimiter struct {
	mu        sync.Mutex
	now       func() time.Time
	limit     int
	span      time.Duration
	clients   map[string]*window
	lastSweep time.Time
}

// NewClientLimiter returns a limiter that allows limit requests per client within span.
func NewClientLimiter(limit int, span time.Duration, now func() time.Time) *ClientLimiter {
	return &ClientLimiter{now: now, limit: limit, span: span, clients: map[string]*window{}, lastSweep: now()}
}

// Allow records a request for key, or reports how long the client must wait.
func (l *ClientLimiter) Allow(key string) (time.Duration, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if now.Sub(l.lastSweep) >= l.span {
		for k, w := range l.clients {
			w.prune(now)
			if len(w.hits) == 0 {
				delete(l.clients, k)
			}
		}
		l.lastSweep = now
	}
	w, ok := l.clients[key]
	if !ok {
		w = &window{limit: l.limit, span: l.span}
		l.clients[key] = w
	}
	if wait := w.wait(now); wait > 0 {
		return wait, false
	}
	w.record(now)
	return 0, true
}
