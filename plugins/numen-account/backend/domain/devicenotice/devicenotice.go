// Package devicenotice tells the person when the recovery words undid changes of the devices lately, from the moment this
// device first saw each fork. The devices another device added or removed show in the list of devices instead.
package devicenotice

import (
	"encoding/hex"
	"fmt"
	"maps"
	"strings"
	"time"

	"github.com/jiva-studio/numen/libs/shared/identity"
)

// Sightings are the moments this device first saw each fork of the account chain, by its key, in Unix seconds.
type Sightings struct {
	seen      map[string]int64
	isUnsaved bool
}

// IsLoaded reports whether the sightings were loaded.
func (s *Sightings) IsLoaded() bool { return s.seen != nil }

// Load takes the stored sightings; nil, from a failed read or none stored, starts with none.
func (s *Sightings) Load(stored map[string]int64) {
	s.seen = stored
	if s.seen == nil {
		s.seen = map[string]int64{}
	}
}

// Record notes the forks not seen before at now, and returns the sightings to store and whether they changed since the
// last stored copy.
func (s *Sightings) Record(now time.Time, forks []identity.Fork) (map[string]int64, bool) {
	isChanged := s.isUnsaved
	for _, fork := range forks {
		if key := GetForkKey(fork); s.seen[key] == 0 {
			s.seen[key] = now.Unix()
			isChanged = true
		}
	}
	return maps.Clone(s.seen), isChanged
}

// MarkStored takes the error of the write of the sightings Record returned; a failed write is written again at the next
// Record.
func (s *Sightings) MarkStored(err error) { s.isUnsaved = err != nil }

// GetLatestNotice returns the last notice of a fork seen within the cooling-off time before now, or "" when none is.
func (s *Sightings) GetLatestNotice(now time.Time) string {
	var text string
	for _, candidate := range ListNotices(now, s.seen) {
		text = candidate
	}
	return text
}

// ListNotices returns the notices of the forks seen within the cooling-off time before now.
func ListNotices(now time.Time, seen map[string]int64) []string {
	var found []string
	for key, sighted := range seen {
		if at := time.Unix(sighted, 0).UTC(); strings.HasPrefix(key, forkKeyPrefix) && now.Sub(at) < identity.CoolingOff {
			found = append(found, GetForkNotice(at))
		}
	}
	return found
}

const noticeDate = "2 Jan 2006"

// forkKeyPrefix starts the key of a fork in the sightings: a fork by the recovery key leaves no entry of the chain that shows what it voided, so
// the moment this device saw it is kept under the hash of its first entry.
const forkKeyPrefix = "fork:"

// GetForkKey returns the key under which the sightings keep the moment this device saw the fork.
func GetForkKey(fork identity.Fork) string { return forkKeyPrefix + hex.EncodeToString(fork.ID[:]) }

// GetForkNotice returns the notice of a fork by the recovery words seen at.
func GetForkNotice(at time.Time) string {
	return fmt.Sprintf("On %s the recovery words undid changes of your devices. If it was not you, someone has your recovery words", at.Format(noticeDate))
}
