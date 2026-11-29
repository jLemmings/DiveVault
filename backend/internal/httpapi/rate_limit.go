package httpapi

import (
	"sync"
	"time"
)

// maxRateLimitKeys bounds memory use under key-spraying (many source IPs).
const maxRateLimitKeys = 100_000

type fixedWindowLimiter struct {
	mu        sync.Mutex
	windows   map[string]rateWindow
	lastSweep time.Time
}

type rateWindow struct {
	ResetAt time.Time
	Count   int
}

func newFixedWindowLimiter() *fixedWindowLimiter {
	return &fixedWindowLimiter{windows: map[string]rateWindow{}}
}

func (l *fixedWindowLimiter) Allow(key string, limit int, windowSeconds int) (bool, int) {
	if l == nil || limit <= 0 {
		return true, 0
	}
	if windowSeconds <= 0 {
		windowSeconds = 60
	}
	window := time.Duration(windowSeconds) * time.Second
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	entry, exists := l.windows[key]
	if !exists {
		l.sweepLocked(now, window)
		if len(l.windows) >= maxRateLimitKeys {
			// Still full of live windows: refuse new keys until windows
			// expire. Resetting instead would let a key-spraying client wipe
			// every other client's counters, including failed-login counts.
			return false, max(1, int(l.nextExpiryLocked(now).Seconds()))
		}
	} else if now.Sub(l.lastSweep) >= window {
		l.sweepLocked(now, window)
	}
	if entry.ResetAt.IsZero() || !now.Before(entry.ResetAt) {
		entry = rateWindow{ResetAt: now.Add(window)}
	}
	entry.Count++
	l.windows[key] = entry
	if entry.Count <= limit {
		return true, 0
	}
	return false, max(1, int(entry.ResetAt.Sub(now).Seconds()))
}

// sweepLocked drops expired windows at most once per window, or immediately
// when the map has grown to maxRateLimitKeys.
func (l *fixedWindowLimiter) sweepLocked(now time.Time, window time.Duration) {
	if len(l.windows) < maxRateLimitKeys && now.Sub(l.lastSweep) < window {
		return
	}
	l.lastSweep = now
	for key, entry := range l.windows {
		if !now.Before(entry.ResetAt) {
			delete(l.windows, key)
		}
	}
}

// nextExpiryLocked returns how long until the earliest live window expires.
func (l *fixedWindowLimiter) nextExpiryLocked(now time.Time) time.Duration {
	next := time.Duration(0)
	for _, entry := range l.windows {
		if wait := entry.ResetAt.Sub(now); next == 0 || wait < next {
			next = wait
		}
	}
	return next
}

func (l *fixedWindowLimiter) size() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.windows)
}
