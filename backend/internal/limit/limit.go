// Package limit slows down repeated attempts, for example at passwords.
package limit

import (
	"sync"
	"time"
)

// Limiter gives every key a number of attempts at once (burst) and then one more per
// interval. The wait for the next attempt is therefore never longer than one interval,
// no matter how many attempts were refused before.
type Limiter struct {
	burst int
	every time.Duration

	mu    sync.Mutex
	used  map[string]time.Time // when the key has all its attempts back
	sweep time.Time            // when to forget the keys that have
	now   func() time.Time
}

// New creates a limiter.
func New(burst int, every time.Duration) *Limiter {
	return &Limiter{burst: burst, every: every, used: make(map[string]time.Time), now: time.Now}
}

// Take uses one attempt. If none is left it uses nothing and returns how long to wait.
func (l *Limiter) Take(key string) (wait time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now, full := l.now(), time.Duration(l.burst)*l.every
	if now.After(l.sweep) {
		for k, t := range l.used {
			if !t.After(now) {
				delete(l.used, k)
			}
		}
		l.sweep = now.Add(full)
	}

	back := l.used[key]
	if back.Before(now) {
		back = now
	}
	back = back.Add(l.every)
	if wait = back.Sub(now) - full; wait > 0 {
		return wait
	}
	l.used[key] = back
	return 0
}

// Return gives an attempt back, for example because the password was right.
func (l *Limiter) Return(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if back, ok := l.used[key]; ok {
		l.used[key] = back.Add(-l.every)
	}
}

// Use is one key in one limiter.
type Use struct {
	Limiter *Limiter
	Key     string
}

// TakeAll uses one attempt of each, or none and returns how long to wait.
func TakeAll(uses ...Use) (wait time.Duration) {
	for i, u := range uses {
		if wait = u.Limiter.Take(u.Key); wait > 0 {
			ReturnAll(uses[:i]...)
			return wait
		}
	}
	return 0
}

// ReturnAll gives one attempt of each back.
func ReturnAll(uses ...Use) {
	for _, u := range uses {
		u.Limiter.Return(u.Key)
	}
}
