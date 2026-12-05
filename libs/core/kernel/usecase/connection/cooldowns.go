package connection

import (
	"sync"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/connection"
)

type version struct {
	id       string
	revision int
}

type cooldownEntry struct {
	until     time.Time
	isForever bool
	reason    connection.FailureReason
}

type notice struct {
	version version
	reason  connection.FailureReason
}

// Cooldowns are the connections set aside, by id and revision, and the notices already given for them. An
// edit changes the revision, so the entry of the old revision no longer matches. A new cooldown of a
// connection allows a new notice. Cooldowns are kept in memory, so a restart allows the notices again.
// Cooldowns are safe for concurrent use.
type Cooldowns struct {
	mu      sync.Mutex
	entries map[version]cooldownEntry
	claimed map[notice]bool
}

// NewCooldowns returns cooldowns that set nothing aside.
func NewCooldowns() *Cooldowns {
	return &Cooldowns{entries: map[version]cooldownEntry{}, claimed: map[notice]bool{}}
}

// Get returns the reason the revision of the connection is set aside at now, and false where it is not.
func (c *Cooldowns) Get(id string, revision int, now time.Time) (connection.FailureReason, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	key := version{id: id, revision: revision}
	entry, found := c.entries[key]
	if !found {
		return entry.reason, false
	}
	if !entry.isForever && !now.Before(entry.until) {
		delete(c.entries, key)
		return entry.reason, false
	}
	return entry.reason, true
}

// Start sets the revision of the connection aside from now for the reason, for as long as
// connection.GetCooldownEnd says.
func (c *Cooldowns) Start(id string, revision int, reason connection.FailureReason, retryAfter time.Duration, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	key := version{id: id, revision: revision}
	for other := range c.entries {
		if other.id == id && other.revision != revision {
			delete(c.entries, other)
		}
	}
	until, isForever := connection.GetCooldownEnd(id, reason, retryAfter, now)
	for given := range c.claimed {
		if given.version == key {
			delete(c.claimed, given)
		}
	}
	c.entries[key] = cooldownEntry{until: until, isForever: isForever, reason: reason}
}

// Claim reports whether the notice of the revision of the connection set aside for the reason is still to
// be given, and marks it given.
func (c *Cooldowns) Claim(id string, revision int, reason connection.FailureReason) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	one := notice{version: version{id: id, revision: revision}, reason: reason}
	if c.claimed[one] {
		return false
	}
	c.claimed[one] = true
	return true
}

// cooldownBook is what the calls ask of the connections set aside.
type cooldownBook interface {
	Get(id string, revision int, now time.Time) (connection.FailureReason, bool)
	Start(id string, revision int, reason connection.FailureReason, retryAfter time.Duration, now time.Time)
	Claim(id string, revision int, reason connection.FailureReason) bool
}
