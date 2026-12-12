package ratelimit

import (
	"testing"
	"time"
)

type clock struct{ t time.Time }

func (c *clock) now() time.Time          { return c.t }
func (c *clock) advance(d time.Duration) { c.t = c.t.Add(d) }
func newClock() *clock                   { return &clock{t: time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)} }

func mustAcquire(t *testing.T, g *Governor) {
	t.Helper()
	if d, ok := g.Acquire(); !ok {
		t.Fatalf("want a call allowed, got denial %+v", d)
	}
}

func mustDeny(t *testing.T, g *Governor, reason Reason, retryAfter time.Duration) {
	t.Helper()
	d, ok := g.Acquire()
	if ok {
		t.Fatal("want a denial, the call was allowed")
	}
	if d.Reason != reason || d.RetryAfter != retryAfter {
		t.Fatalf("got %+v, want reason %d retry after %s", d, reason, retryAfter)
	}
}

func TestGovernorMinuteLimit(t *testing.T) {
	c := newClock()
	g := NewGovernor(2, 100, time.Hour, c.now)

	mustAcquire(t, g)
	mustAcquire(t, g)
	mustDeny(t, g, ReasonMinute, time.Minute)

	c.advance(30 * time.Second)
	mustDeny(t, g, ReasonMinute, 30*time.Second)

	c.advance(30 * time.Second)
	mustAcquire(t, g)
}

func TestGovernorDayLimitIsRolling(t *testing.T) {
	c := newClock()
	g := NewGovernor(100, 2, time.Hour, c.now)

	mustAcquire(t, g)
	c.advance(time.Hour)
	mustAcquire(t, g)
	mustDeny(t, g, ReasonDay, 23*time.Hour)

	c.advance(23 * time.Hour)
	mustAcquire(t, g)
}

func TestGovernorDenialTakesNothing(t *testing.T) {
	c := newClock()
	g := NewGovernor(1, 2, time.Hour, c.now)

	mustAcquire(t, g)
	mustDeny(t, g, ReasonMinute, time.Minute)
	mustDeny(t, g, ReasonMinute, time.Minute)

	c.advance(time.Minute)
	mustAcquire(t, g)
}

func TestGovernorBreaker(t *testing.T) {
	c := newClock()
	g := NewGovernor(10, 10, time.Hour, c.now)

	g.Trip()
	mustDeny(t, g, ReasonBreaker, time.Hour)

	c.advance(time.Hour)
	mustAcquire(t, g)
}

func TestClientLimiter(t *testing.T) {
	c := newClock()
	l := NewClientLimiter(1, time.Minute, c.now)

	if _, ok := l.Allow("a"); !ok {
		t.Fatal("first request from a denied")
	}
	if wait, ok := l.Allow("a"); ok || wait != time.Minute {
		t.Fatalf("second request from a: ok=%v wait=%s", ok, wait)
	}
	if _, ok := l.Allow("b"); !ok {
		t.Fatal("first request from b denied")
	}

	c.advance(time.Minute)
	if _, ok := l.Allow("a"); !ok {
		t.Fatal("request from a after the window denied")
	}
	if _, stale := l.clients["b"]; stale {
		t.Fatal("idle client b was not swept")
	}
}
