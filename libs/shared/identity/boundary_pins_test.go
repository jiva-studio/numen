package identity_test

import (
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/identity"
)

type pinnedEntry struct {
	isRevoked bool
	version   uint64
	hash      [32]byte
}

func TestBoundaryPins(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	chain := m.revokeSecondAt(t, phoneBoundaries())
	cases := []struct {
		name    string
		log     []byte
		entries []pinnedEntry
		head    uint64
		want    error
	}{
		{"an entry of the revoked device in a catalog that reaches the boundary", catalogLog(),
			[]pinnedEntry{{true, 1, fill(0x11)}, {false, 5, fill(0xa7)}}, 5, nil},
		{"an entry of the revoked device in a catalog past the boundary", catalogLog(),
			[]pinnedEntry{{true, 4, fill(0x11)}, {true, 5, fill(0xa7)}, {false, 6, fill(0x22)}}, 6, nil},
		{"an entry of the revoked device in a catalog that ends before the boundary", catalogLog(),
			[]pinnedEntry{{true, 1, fill(0x11)}, {false, 4, fill(0x22)}}, 4, identity.ErrShortOfBoundary},
		{"another entry of an active device at the boundary", catalogLog(),
			[]pinnedEntry{{true, 1, fill(0x11)}, {false, 5, fill(0x22)}}, 5, identity.ErrOffBoundary},
		{"an entry of the revoked device in a share log that ends before its boundary", shareLog(),
			[]pinnedEntry{{true, 2, fill(0x11)}}, 2, identity.ErrShortOfBoundary},
		{"another entry at the share log boundary", shareLog(),
			[]pinnedEntry{{true, 2, fill(0x11)}, {false, 3, fill(0xa7)}}, 3, identity.ErrOffBoundary},
		{"the entry of the revoked device at the boundary as the head", catalogLog(),
			[]pinnedEntry{{true, 5, fill(0xa7)}}, 5, nil},
		{"the revoked device above the boundary leaves earlier versions unpinned", catalogLog(),
			[]pinnedEntry{{true, 6, fill(0x22)}, {false, 5, fill(0x11)}}, 6, nil},
		{"entries of the active device only, short of the boundary", catalogLog(),
			[]pinnedEntry{{false, 1, fill(0x11)}, {false, 2, fill(0x22)}}, 2, nil},
		{"an entry of the revoked device in a log without a boundary", otherLog(),
			[]pinnedEntry{{true, 1, fill(0x11)}}, 1, nil},
	}
	for _, c := range cases {
		pins := chain.GetRoster().NewBoundaryPins(c.log)
		var err error
		for _, entry := range c.entries {
			sign := m.first.Public().Sign
			if entry.isRevoked {
				sign = m.second.Public().Sign
			}
			if err = pins.Pin(sign, entry.version, entry.hash); err != nil {
				break
			}
		}
		if err == nil {
			err = pins.CheckReached(c.head)
		}
		if !errors.Is(err, c.want) {
			t.Errorf("%s: error = %v, want %v", c.name, err, c.want)
		}
	}
}
