// Package devicenotice tells the person when another device added or removed devices of the identity lately, or when the
// recovery words undid changes of the devices.
package devicenotice

import (
	"bytes"
	"context"
	"encoding/hex"
	"fmt"
	"maps"
	"strings"
	"sync"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

const noticeKey = "device-revoked-others"

// Deps are what the notices need.
type Deps struct {
	Health    ports.Health
	Clock     ports.Clock
	Sightings ports.EntrySightings
}

// Notices raises and clears the health item of the changes of the devices, and keeps when this device first saw each entry
// of the chain.
type Notices struct {
	deps      Deps
	mu        sync.Mutex
	isRaised  bool
	isClean   bool
	seen      map[string]int64
	isFresh   bool
	isUnsaved bool
}

// NewNotices returns the notices over the dependencies.
func NewNotices(deps Deps) *Notices {
	return &Notices{deps: deps, mu: sync.Mutex{}, isRaised: false, isClean: false, seen: nil, isFresh: false, isUnsaved: false}
}

// Report raises the latest notice of the chain for the device of the own key, or clears the item when none is recent.
func (n *Notices) Report(ctx context.Context, chain identity.Chain, own []byte, forks ...identity.Fork) {
	n.mu.Lock()
	defer n.mu.Unlock()
	var text string
	now := n.deps.Clock.Now()
	for _, candidate := range listNotices(chain, own, now, n.recordSightings(ctx, chain, now, forks)) {
		text = candidate
	}
	switch {
	case text != "":
		if n.deps.Health.Report(ctx, health.Item{Key: noticeKey, Severity: health.Warning, Text: text}) == nil {
			n.isRaised = true
		}
	case (n.isRaised || !n.isClean) && n.deps.Health.Clear(ctx, noticeKey) == nil:
		n.isRaised, n.isClean = false, true
	}
}

func (n *Notices) recordSightings(ctx context.Context, chain identity.Chain, now time.Time, forks []identity.Fork) map[string]int64 {
	if n.seen == nil {
		stored, err := n.deps.Sightings.ReadEntrySightings(ctx)
		n.seen, n.isFresh = stored, err == nil && stored == nil
		if n.seen == nil {
			n.seen = map[string]int64{}
		}
	}
	isChanged := n.isFresh || n.isUnsaved
	for id, signed := range listEntries(chain) {
		if _, isKnown := n.seen[id]; isKnown {
			continue
		}
		n.seen[id] = now.Unix()
		// The first look of a device with no record takes the entries already in the chain at their signers' time: the person who linked the device saw them.
		if n.isFresh {
			n.seen[id] = min(signed.Unix(), now.Unix())
		}
		isChanged = true
	}
	for _, fork := range forks {
		if key := getForkKey(fork); n.seen[key] == 0 {
			n.seen[key] = now.Unix()
			isChanged = true
		}
	}
	n.isFresh = false
	if isChanged {
		n.isUnsaved = n.deps.Sightings.WriteEntrySightings(ctx, maps.Clone(n.seen)) != nil
	}
	return n.seen
}

func listEntries(chain identity.Chain) map[string]time.Time {
	found := map[string]time.Time{}
	for _, revocation := range chain.ListDeviceRevocations() {
		found[hex.EncodeToString(revocation.ID[:])] = revocation.At
	}
	for _, addition := range chain.ListDeviceAdditions() {
		found[hex.EncodeToString(addition.ID[:])] = addition.At
	}
	return found
}

func listNotices(chain identity.Chain, own []byte, now time.Time, seen map[string]int64) []string {
	var found []string
	for _, revocation := range chain.ListDeviceRevocations() {
		at, isRecent := getSightingAt(seen, revocation.ID, now)
		if !bytes.Equal(revocation.By, own) && isRecent {
			found = append(found, getRevokedNotice(at))
		}
	}
	for _, addition := range chain.ListDeviceAdditions() {
		at, isRecent := getSightingAt(seen, addition.ID, now)
		if !bytes.Equal(addition.By, own) && !bytes.Equal(addition.Device, own) && isRecent {
			found = append(found, getAddedNotice(at))
		}
	}
	for key, sighted := range seen {
		if at := time.Unix(sighted, 0).UTC(); strings.HasPrefix(key, forkKeyPrefix) && now.Sub(at) < identity.CoolingOff {
			found = append(found, getForkNotice(at))
		}
	}
	return found
}

func getSightingAt(seen map[string]int64, id [32]byte, now time.Time) (at time.Time, isRecent bool) {
	at = time.Unix(seen[hex.EncodeToString(id[:])], 0).UTC()
	return at, now.Sub(at) < identity.CoolingOff
}

const noticeDate = "2 Jan 2006"

func getRevokedNotice(at time.Time) string {
	return fmt.Sprintf("A device removed another device from the identity on %s. If it was not you, restore with the recovery words", at.Format(noticeDate))
}

func getAddedNotice(at time.Time) string {
	return fmt.Sprintf("A device added another device to the identity on %s. If it was not you, restore with the recovery words", at.Format(noticeDate))
}

// forkKeyPrefix starts the key of a fork in the sightings: a fork by the recovery key leaves no entry of the chain that shows what it voided, so
// the moment this device saw it is kept under the hash of its first entry.
const forkKeyPrefix = "fork:"

func getForkKey(fork identity.Fork) string { return forkKeyPrefix + hex.EncodeToString(fork.ID[:]) }

func getForkNotice(at time.Time) string {
	return fmt.Sprintf("On %s the recovery words undid changes of your devices. If it was not you, someone has your recovery words", at.Format(noticeDate))
}
