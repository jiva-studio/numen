package identity

import (
	"bytes"
	"crypto/ed25519"
	"errors"
)

var (
	// ErrOffBoundary means the entry of a log at the version of a pinned boundary is not the one the revoke recorded.
	ErrOffBoundary = errors.New("identity: the entry at the version of a boundary is not the recorded one")
	// ErrShortOfBoundary means a log holds an entry of a revoked device below its boundary and ends before the boundary.
	ErrShortOfBoundary = errors.New("identity: the log ends before the boundary of a revoked device that wrote an entry of it")
)

type pin struct {
	version uint64
	hash    [32]byte
}

// BoundaryPins hold the boundaries a log must reach for the entries of revoked devices below them to count. The entry at
// the version of each boundary must carry the recorded hash; the previous-hash links of the log then fix every entry
// before it, so a revoked key cannot sign another log that stops short of the boundary.
type BoundaryPins struct {
	roster Roster
	log    []byte
	pins   map[pin]struct{}
}

// NewBoundaryPins returns the pins of the log of the id with no boundary pinned yet.
func (r Roster) NewBoundaryPins(log []byte) BoundaryPins {
	return BoundaryPins{roster: r, log: bytes.Clone(log), pins: map[pin]struct{}{}}
}

// Pin checks the entry the device wrote at the version against the boundaries pinned so far, and pins the boundary of the
// device when it is revoked and the entry lies below its boundary.
func (p BoundaryPins) Pin(sign ed25519.PublicKey, version uint64, hash [32]byte) error {
	for pinned := range p.pins {
		if pinned.version == version && pinned.hash != hash {
			return ErrOffBoundary
		}
	}
	if p.roster.IsActive(sign) {
		return nil
	}
	boundaries, _ := p.roster.GetBoundaries(sign)
	for _, boundary := range boundaries {
		if bytes.Equal(boundary.Log, p.log) && version < boundary.Version {
			p.pins[pin{version: boundary.Version, hash: boundary.Hash}] = struct{}{}
		}
	}
	return nil
}

// CheckReached returns ErrShortOfBoundary when the head of the log is below a pinned boundary.
func (p BoundaryPins) CheckReached(head uint64) error {
	for pinned := range p.pins {
		if pinned.version > head {
			return ErrShortOfBoundary
		}
	}
	return nil
}
