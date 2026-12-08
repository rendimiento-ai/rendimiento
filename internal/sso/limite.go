package sso

import (
	"sync"
	"time"
)

// Limite counts failed sign-ins by key (an address, or a connection and a
// username) and says when a key has failed too often lately: a password is
// not guessed by trying it thousands of times. It lives in memory: a restart
// forgets it, which costs a guesser a few seconds, not the limit.
type Limite struct {
	// Max failures in Window; past it, the key waits until the oldest one
	// leaves the window.
	Max    int
	Window time.Duration
	Now    func() time.Time

	mu    sync.Mutex
	fails map[string][]time.Time
}

// maxKeys bounds the memory: past it, the oldest keys' records go first.
const maxKeys = 50000

func (l *Limite) now() time.Time {
	if l.Now != nil {
		return l.Now()
	}
	return time.Now()
}

// Wait is how long the key must wait before trying again: 0 when it may try
// now.
func (l *Limite) Wait(key string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	f := l.recent(key, now)
	if len(f) < l.Max {
		return 0
	}
	return f[0].Add(l.Window).Sub(now)
}

// Fail records a failed try of the key.
func (l *Limite) Fail(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.fails == nil {
		l.fails = map[string][]time.Time{}
	}
	now := l.now()
	f := append(l.recent(key, now), now)
	if len(f) > l.Max {
		f = f[len(f)-l.Max:]
	}
	l.fails[key] = f
	if len(l.fails) > maxKeys {
		l.sweep(now)
	}
}

// Forget clears a key's failures (it signed in).
func (l *Limite) Forget(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.fails, key)
}

// recent is the key's failures inside the window (and drops the older).
func (l *Limite) recent(key string, now time.Time) []time.Time {
	f := l.fails[key]
	i := 0
	for i < len(f) && now.Sub(f[i]) >= l.Window {
		i++
	}
	if i == len(f) {
		delete(l.fails, key)
		return nil
	}
	f = f[i:]
	l.fails[key] = f
	return f
}

// sweep drops keys with nothing in the window; if there are still too
// many, the ones whose last failure is oldest.
func (l *Limite) sweep(now time.Time) {
	for k := range l.fails {
		l.recent(k, now)
	}
	for len(l.fails) > maxKeys {
		var oldest string
		var at time.Time
		for k, f := range l.fails {
			if last := f[len(f)-1]; oldest == "" || last.Before(at) {
				oldest, at = k, last
			}
		}
		delete(l.fails, oldest)
	}
}
