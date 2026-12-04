package identity

import (
	"bytes"
	"crypto/ed25519"
	"encoding/binary"
	"fmt"
	"slices"
)

// MaxLogIDSize is the largest id of a log in a LogPosition.
const MaxLogIDSize = 32

// LogPosition is an entry of a log that a plugin keeps outside the chain: the id of the log, the version of the entry and its hash.
type LogPosition struct {
	Log     []byte
	Version uint64
	Hash    [32]byte
}

// GetBoundaries returns the boundaries the revoke of the device recorded; false when the chain does not revoke it.
func (r Roster) GetBoundaries(device ed25519.PublicKey) ([]LogPosition, bool) {
	for _, entry := range r.chain.entries[min(1, len(r.chain.entries)):] {
		if entry.Kind == KindRevokeDevice && entry.Revoke != nil && bytes.Equal(entry.Revoke.Device, device) {
			return clonePositions(entry.Revoke.Boundaries), true
		}
	}
	return nil, false
}

// IsTrustedAt reports whether the device may be the author of the entry at the position: an active device at any position, a revoked
// device below the version of the boundary its revoke recorded for the log, or at that version with that hash. It is false for an
// unknown key and for a revoked device with no boundary for the log.
func (r Roster) IsTrustedAt(sign ed25519.PublicKey, at LogPosition) bool {
	if r.IsActive(sign) {
		return true
	}
	boundaries, revoked := r.GetBoundaries(sign)
	if !revoked {
		return false
	}
	for _, boundary := range boundaries {
		if bytes.Equal(boundary.Log, at.Log) {
			return at.Version < boundary.Version || (at.Version == boundary.Version && at.Hash == boundary.Hash)
		}
	}
	return false
}

func clonePositions(positions []LogPosition) []LogPosition {
	out := make([]LogPosition, 0, len(positions))
	for _, one := range positions {
		out = append(out, LogPosition{Log: bytes.Clone(one.Log), Version: one.Version, Hash: one.Hash})
	}
	return out
}

func sortPositions(positions []LogPosition) []LogPosition {
	sorted := clonePositions(positions)
	slices.SortStableFunc(sorted, func(a, b LogPosition) int { return bytes.Compare(a.Log, b.Log) })
	return sorted
}

func checkBoundaries(boundaries []LogPosition, i int) error {
	for j, boundary := range boundaries {
		if len(boundary.Log) == 0 || len(boundary.Log) > MaxLogIDSize {
			return fmt.Errorf("%w: entry %d names a log id of %d bytes", ErrMalformed, i, len(boundary.Log))
		}
		if boundary.Version == 0 {
			return fmt.Errorf("%w: entry %d names version 0 of a log", ErrMalformed, i)
		}
		if j > 0 && bytes.Compare(boundaries[j-1].Log, boundary.Log) >= 0 {
			return fmt.Errorf("%w: entry %d names logs that are not strictly ascending", ErrMalformed, i)
		}
	}
	return nil
}

func appendBoundaries(out []byte, boundaries []LogPosition) []byte {
	out = binary.AppendUvarint(out, uint64(len(boundaries)))
	for _, boundary := range boundaries {
		out = binary.AppendUvarint(out, uint64(len(boundary.Log)))
		out = append(out, boundary.Log...)
		out = binary.AppendUvarint(out, boundary.Version)
		out = append(out, boundary.Hash[:]...)
	}
	return out
}

func readBoundaries(r *reader) []LogPosition {
	count := r.uvarint()
	if count > uint64(len(r.b)) {
		r.fail()
		return nil
	}
	var boundaries []LogPosition
	for range count {
		boundary := LogPosition{Log: r.sized(), Version: r.uvarint()}
		copy(boundary.Hash[:], r.take(32))
		boundaries = append(boundaries, boundary)
	}
	return boundaries
}
