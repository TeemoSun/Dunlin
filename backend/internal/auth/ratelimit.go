package auth

import (
	"sync"
	"time"
)

// failureLimiter is an in-memory, per-client-IP failed-credential limiter.
// After maxFailures failures within window the IP is blocked for blockDuration.
// Blocks expire automatically and state is lost on restart, so a client can
// never be locked out permanently.
//
// It guards login, second-factor verification and re-authentication checks.
type failureLimiter struct {
	mu          sync.Mutex
	entries     map[string]*failureEntry
	maxFailures int
	window      time.Duration
	block       time.Duration
}

type failureEntry struct {
	windowStart  time.Time
	failures     int
	blockedUntil time.Time
}

func newFailureLimiter(maxFailures int, window, block time.Duration) *failureLimiter {
	if maxFailures < 1 {
		maxFailures = 1
	}
	return &failureLimiter{
		entries:     make(map[string]*failureEntry),
		maxFailures: maxFailures,
		window:      window,
		block:       block,
	}
}

// blocked reports whether ip is currently blocked and until when.
func (l *failureLimiter) blocked(ip string, now time.Time) (time.Time, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	entry, ok := l.entries[ip]
	if !ok {
		return time.Time{}, false
	}
	if entry.blockedUntil.After(now) {
		return entry.blockedUntil, true
	}
	// A block may have expired. If the failure window has also elapsed the
	// entry carries no information any more; drop it.
	if !entry.blockedUntil.IsZero() {
		entry.blockedUntil = time.Time{}
	}
	if entry.windowStart.IsZero() || now.Sub(entry.windowStart) > l.window {
		delete(l.entries, ip)
	}
	return time.Time{}, false
}

// recordFailure records one failed credential check for ip.
func (l *failureLimiter) recordFailure(ip string, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	entry, ok := l.entries[ip]
	if !ok {
		entry = &failureEntry{}
		l.entries[ip] = entry
	}
	if entry.blockedUntil.After(now) {
		return
	}
	if !entry.blockedUntil.IsZero() {
		entry.blockedUntil = time.Time{}
	}
	if entry.windowStart.IsZero() || now.Sub(entry.windowStart) > l.window {
		entry.windowStart = now
		entry.failures = 0
	}
	entry.failures++
	if entry.failures >= l.maxFailures {
		entry.failures = 0
		entry.windowStart = time.Time{}
		entry.blockedUntil = now.Add(l.block)
	}
	if len(l.entries) > 512 {
		l.pruneLocked(now)
	}
}

// clear removes the failure state for ip (called after a successful login).
func (l *failureLimiter) clear(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.entries, ip)
}

func (l *failureLimiter) pruneLocked(now time.Time) {
	for ip, entry := range l.entries {
		if entry.blockedUntil.After(now) {
			continue
		}
		if entry.windowStart.IsZero() || now.Sub(entry.windowStart) > l.window {
			delete(l.entries, ip)
		}
	}
}
