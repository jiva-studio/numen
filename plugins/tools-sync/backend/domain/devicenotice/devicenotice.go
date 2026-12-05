// Package devicenotice tells the person when another device added or removed devices of the identity lately, or when the
// recovery words undid changes of the devices, from the moments this device first saw each entry of the chain.
package devicenotice

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"maps"
	"strings"
	"time"

	"github.com/jiva-studio/numen/libs/shared/identity"
)

// Sightings are the moments this device first saw each entry of the account chain and each fork, by the hex id of the
// entry, in Unix seconds.
type Sightings struct {
	seen      map[string]int64
	isFresh   bool
	isUnsaved bool
}

// IsLoaded reports whether the sightings were loaded.
func (s *Sightings) IsLoaded() bool { return s.seen != nil }

// Load takes the stored sightings and the error of their read. A read that found no record makes the next Record take
// the entries already in the chain at their signers' time.
func (s *Sightings) Load(stored map[string]int64, err error) {
	s.seen, s.isFresh = stored, err == nil && stored == nil
	if s.seen == nil {
		s.seen = map[string]int64{}
	}
}

// Record notes the entries of the chain and the forks not seen before at now, and returns the sightings to store and
// whether they changed since the last stored copy.
func (s *Sightings) Record(chain identity.Chain, now time.Time, forks []identity.Fork) (map[string]int64, bool) {
	isChanged := s.isFresh || s.isUnsaved
	for id, signed := range listEntries(chain) {
		if _, isKnown := s.seen[id]; isKnown {
			continue
		}
		s.seen[id] = now.Unix()
		// The first look of a device with no record takes the entries already in the chain at their signers' time: the person who linked the device saw them.
		if s.isFresh {
			s.seen[id] = min(signed.Unix(), now.Unix())
		}
		isChanged = true
	}
	for _, fork := range forks {
		if key := GetForkKey(fork); s.seen[key] == 0 {
			s.seen[key] = now.Unix()
			isChanged = true
		}
	}
	s.isFresh = false
	return maps.Clone(s.seen), isChanged
}

// MarkStored takes the error of the write of the sightings Record returned; a failed write is written again at the next
// Record.
func (s *Sightings) MarkStored(err error) { s.isUnsaved = err != nil }

// GetLatestNotice returns the last notice of the chain for the device of the own key, or "" when no change is recent.
func (s *Sightings) GetLatestNotice(chain identity.Chain, own []byte, now time.Time) string {
	var text string
	for _, candidate := range ListNotices(chain, own, now, s.seen) {
		text = candidate
	}
	return text
}

// ListNotices returns the notices of the changes of the devices made by another device and of the forks, seen within the
// cooling-off time before now.
func ListNotices(chain identity.Chain, own []byte, now time.Time, seen map[string]int64) []string {
	var found []string
	for _, revocation := range chain.GetRoster().ListDeviceRevocations() {
		at, isRecent := getSightingAt(seen, revocation.ID, now)
		if !bytes.Equal(revocation.By, own) && isRecent {
			found = append(found, GetRevokedNotice(at))
		}
	}
	for _, addition := range chain.GetRoster().ListDeviceAdditions() {
		at, isRecent := getSightingAt(seen, addition.ID, now)
		if !bytes.Equal(addition.By, own) && !bytes.Equal(addition.Device, own) && isRecent {
			found = append(found, GetAddedNotice(at))
		}
	}
	for key, sighted := range seen {
		if at := time.Unix(sighted, 0).UTC(); strings.HasPrefix(key, forkKeyPrefix) && now.Sub(at) < identity.CoolingOff {
			found = append(found, GetForkNotice(at))
		}
	}
	return found
}

func listEntries(chain identity.Chain) map[string]time.Time {
	found := map[string]time.Time{}
	for _, revocation := range chain.GetRoster().ListDeviceRevocations() {
		found[hex.EncodeToString(revocation.ID[:])] = revocation.At
	}
	for _, addition := range chain.GetRoster().ListDeviceAdditions() {
		found[hex.EncodeToString(addition.ID[:])] = addition.At
	}
	return found
}

func getSightingAt(seen map[string]int64, id [32]byte, now time.Time) (at time.Time, isRecent bool) {
	at = time.Unix(seen[hex.EncodeToString(id[:])], 0).UTC()
	return at, now.Sub(at) < identity.CoolingOff
}

const noticeDate = "2 Jan 2006"

// GetRevokedNotice returns the notice of a device another device removed at.
func GetRevokedNotice(at time.Time) string {
	return fmt.Sprintf("A device removed another device from the identity on %s. If it was not you, restore with the recovery words", at.Format(noticeDate))
}

// GetAddedNotice returns the notice of a device added by another device, which asks the person to restore when it was not them.
func GetAddedNotice(at time.Time) string {
	return fmt.Sprintf("A device added another device to the identity on %s. If it was not you, restore with the recovery words", at.Format(noticeDate))
}

// forkKeyPrefix starts the key of a fork in the sightings: a fork by the recovery key leaves no entry of the chain that shows what it voided, so
// the moment this device saw it is kept under the hash of its first entry.
const forkKeyPrefix = "fork:"

// GetForkKey returns the key under which the sightings keep the moment this device saw the fork.
func GetForkKey(fork identity.Fork) string { return forkKeyPrefix + hex.EncodeToString(fork.ID[:]) }

// GetForkNotice returns the notice of a fork by the recovery words seen at.
func GetForkNotice(at time.Time) string {
	return fmt.Sprintf("On %s the recovery words undid changes of your devices. If it was not you, someone has your recovery words", at.Format(noticeDate))
}
