package service

import (
	"sync"
	"time"
)

// signageTTL bounds how stale a display can be when nothing changed: every
// screen polls on the same minute tick, and they all read the same snapshot.
const signageTTL = 5 * time.Second

// signageCache holds the last snapshot per screen slug. Only existing screens
// are stored (unknown slugs fail before), so it cannot grow beyond them.
type signageCache struct {
	mu      sync.Mutex
	entries map[string]signageEntry
}

type signageEntry struct {
	view SignageView
	at   time.Time
}

func (c *signageCache) get(slug string, now time.Time) (SignageView, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[slug]
	if !ok || now.Sub(e.at) >= signageTTL || now.Before(e.at) {
		return SignageView{}, false
	}
	return e.view, true
}

func (c *signageCache) put(slug string, view SignageView, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = map[string]signageEntry{}
	}
	c.entries[slug] = signageEntry{view: view, at: now}
}

func (c *signageCache) clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	clear(c.entries)
}
