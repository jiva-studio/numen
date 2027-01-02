package identity

import (
	"crypto/rand"
	"errors"
	"slices"
	"testing"
	"time"
)

func TestBoundaryPinsRequireAnEarlierEntryInTheSameLog(t *testing.T) {
	t.Parallel()
	f := newForgery(t)
	boundary := LogPosition{Log: []byte("notes"), Version: 5, Hash: [32]byte{0xa7}}
	chain := f.resign(func(e *Entry) { e.Revoke.Boundaries = []LogPosition{boundary} })
	if err := chain.Verify(); err != nil {
		t.Fatal(err)
	}
	roster := chain.GetRoster()
	for _, version := range []uint64{boundary.Version - 1, boundary.Version} {
		pins := roster.NewBoundaryPins(boundary.Log)
		if err := pins.Pin(f.revoked.Sign, version, boundary.Hash); err != nil {
			t.Fatalf("version %d: Pin() = %v", version, err)
		}
		_, pinned := pins.pins[pin{version: boundary.Version, hash: boundary.Hash}]
		if pinned != (version < boundary.Version) {
			t.Errorf("version %d: pinned = %v", version, pinned)
		}
	}
	if roster.IsTrustedAt(f.revoked.Sign, LogPosition{Log: []byte("other"), Version: 1}) {
		t.Error("the revoked device has no boundary for the other log")
	}
	if _, ok := roster.GetBoundaries(f.other.Public().Sign); ok {
		t.Error("the active device has a revocation boundary")
	}
}

func TestVerify_RefusesSignedBoundariesThatAreNotStrictlyAscendingByLog(t *testing.T) {
	t.Parallel()
	f := newForgery(t)
	catalog := LogPosition{Log: []byte{0x01}, Version: 5, Hash: [32]byte{0xa7}}
	share := LogPosition{Log: []byte{0x02, 0x5c}, Version: 3, Hash: [32]byte{0xb8}}
	cases := map[string][]LogPosition{
		"another order":      {share, catalog},
		"the same log twice": {catalog, catalog},
	}
	for name, boundaries := range cases {
		chain := f.resign(func(e *Entry) { e.Revoke.Boundaries = boundaries })
		if err := chain.Verify(); !errors.Is(err, ErrMalformed) {
			t.Errorf("%s: error = %v, want ErrMalformed", name, err)
		}
	}
}

func TestVerify_AcceptsSignedBoundariesInAscendingOrder(t *testing.T) {
	t.Parallel()
	f := newForgery(t)
	boundaries := []LogPosition{
		{Log: []byte{0x01}, Version: 5, Hash: [32]byte{0xa7}},
		{Log: []byte{0x02, 0x5c}, Version: 3, Hash: [32]byte{0xb8}},
	}
	chain := f.resign(func(e *Entry) { e.Revoke.Boundaries = boundaries })
	if err := chain.Verify(); err != nil {
		t.Errorf("Verify() = %v", err)
	}
}

func TestVerify_RefusesARotationThatCarriesBoundaries(t *testing.T) {
	t.Parallel()
	recovery, err := newRecoveryKey([32]byte{1}, [32]byte{2})
	if err != nil {
		t.Fatal(err)
	}
	keys, err := NewAccountKeys(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	chain, err := NewChain(recovery, keys, time.Unix(1_700_000_000, 0))
	if err != nil {
		t.Fatal(err)
	}
	rotated, _, err := chain.RotateKeys(recovery, keys, rand.Reader, time.Unix(1_700_000_100, 0))
	if err != nil {
		t.Fatalf("RotateKeys() = %v", err)
	}
	entries := slices.Clone(rotated.entries)
	last := entries[len(entries)-1]
	rotation := *last.Revoke
	rotation.Boundaries = []LogPosition{{Log: []byte{0x01}, Version: 5, Hash: [32]byte{0xa7}}}
	last.Revoke = &rotation
	entries[len(entries)-1] = last
	entries.sign(len(entries)-1, recovery)

	if err := (Chain{entries: entries}).Verify(); !errors.Is(err, ErrMalformed) {
		t.Errorf("Verify() = %v, want ErrMalformed", err)
	}
}
