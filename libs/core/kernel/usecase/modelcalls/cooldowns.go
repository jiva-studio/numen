package modelcalls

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
	waitUntil time.Time
}

type notice struct {
	version version
	reason  connection.FailureReason
}

// Cooldowns are the connections set aside, by id and revision, and the notices already given for them. An
// edit changes the revision, so the entry of the old revision no longer matches. A new cooldown allows
// a new notice. An unavailable service that gave no wait allows another notice after it answers.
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

// Start sets the revision aside for a positive wait or until an edit. A failure with no cooldown
// keeps the notice of the same failure until the service answers.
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
	if !isForever && !until.After(now) {
		return
	}
	for given := range c.claimed {
		if given.version == key {
			delete(c.claimed, given)
		}
	}
	var waitUntil time.Time
	if retryAfter > 0 {
		waitUntil = now.Add(retryAfter)
	}
	c.entries[key] = cooldownEntry{until: until, isForever: isForever, reason: reason, waitUntil: waitUntil}
}

// RecordAnswer ends the failure of an unavailable service for this revision.
func (c *Cooldowns) RecordAnswer(id string, revision int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	key := version{id: id, revision: revision}
	for given := range c.claimed {
		if given.version == key && (given.reason == connection.FailureReasonUnavailable || given.reason.IsModelDownload()) {
			delete(c.claimed, given)
		}
	}
}

// GetWait returns what is left at now of the wait the service asked for when the revision of the connection was
// set aside, as the service asked for it and not cut to the cooldown, and zero where it asked for none.
func (c *Cooldowns) GetWait(id string, revision int, now time.Time) time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, found := c.entries[version{id: id, revision: revision}]
	if !found || entry.waitUntil.IsZero() {
		return 0
	}
	return max(entry.waitUntil.Sub(now), 0)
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
	GetWait(id string, revision int, now time.Time) time.Duration
	Start(id string, revision int, reason connection.FailureReason, retryAfter time.Duration, now time.Time)
	RecordAnswer(id string, revision int)
	Claim(id string, revision int, reason connection.FailureReason) bool
}
