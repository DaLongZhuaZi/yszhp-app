// Package catalog is the OpenList read-only client: directory listing and
// remote search, all metadata calls serialized through RequestRateLimiter.
package catalog

import (
	"context"
	"sync"
	"time"
)

// minAllowedInterval is the clamp floor for the throttle interval: 2000ms,
// same as the Flutter build (AppConfig.minThrottleMs).
const minAllowedInterval = 2000 * time.Millisecond

// DefaultMinInterval is the default throttle interval (2000ms).
const DefaultMinInterval = 2000 * time.Millisecond

// RequestRateLimiter serializes OpenList metadata API calls so consecutive
// calls start at least minInterval apart. It mirrors the Flutter build's
// RequestRateLimiter: the interval is clamped to a 2000ms floor, and the
// timestamp is taken when a call starts (not when it finishes).
//
// The mutex is held for the whole scheduled call, so calls run strictly
// one at a time in arrival order.
type RequestRateLimiter struct {
	mu          sync.Mutex
	minInterval time.Duration
	lastStart   time.Time
	now         func() time.Time
	sleep       func(context.Context, time.Duration) error
}

// NewRequestRateLimiter builds a limiter. Intervals below the 2000ms floor
// are clamped up to it.
func NewRequestRateLimiter(minInterval time.Duration) *RequestRateLimiter {
	if minInterval < minAllowedInterval {
		minInterval = minAllowedInterval
	}
	return &RequestRateLimiter{
		minInterval: minInterval,
		now:         time.Now,
		sleep:       sleepContext,
	}
}

// MinInterval returns the effective throttle interval.
func (l *RequestRateLimiter) MinInterval() time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.minInterval
}

// SetMinInterval updates the interval, clamping below the 2000ms floor.
func (l *RequestRateLimiter) SetMinInterval(d time.Duration) {
	if d < minAllowedInterval {
		d = minAllowedInterval
	}
	l.mu.Lock()
	l.minInterval = d
	l.mu.Unlock()
}

// Schedule runs fn after waiting out the throttle interval. Calls are
// serialized: while one call runs (or waits), later calls queue behind it.
func Schedule[T any](l *RequestRateLimiter, ctx context.Context, fn func(context.Context) (T, error)) (T, error) {
	var zero T
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.lastStart.IsZero() && l.minInterval > 0 {
		if wait := l.minInterval - l.now().Sub(l.lastStart); wait > 0 {
			if err := l.sleep(ctx, wait); err != nil {
				return zero, err
			}
		}
	}
	l.lastStart = l.now()
	return fn(ctx)
}

// sleepContext sleeps for d or until ctx is done.
func sleepContext(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
