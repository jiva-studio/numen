package identity_test

import (
	"bytes"
	"crypto/rand"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/identity"
)

func catalogLog() []byte { return []byte{0x01} }

func shareLog() []byte { return append([]byte{0x02}, bytes.Repeat([]byte{0x5c}, 16)...) }

func otherLog() []byte { return append([]byte{0x02}, bytes.Repeat([]byte{0x3e}, 16)...) }

func fill(b byte) [32]byte {
	var hash [32]byte
	for i := range hash {
		hash[i] = b
	}
	return hash
}

func position(log []byte, version uint64, hash [32]byte) identity.LogPosition {
	return identity.LogPosition{Log: log, Version: version, Hash: hash}
}

func (m team) revokeSecondAt(tb testing.TB, boundaries []identity.LogPosition) identity.Chain {
	tb.Helper()
	chain, _, err := m.chain.RevokeDevice(m.first, m.firstKeys, m.second.Public().Sign, boundaries, rand.Reader, epoch().Add(time.Hour))
	if err != nil {
		tb.Fatalf("RevokeDevice() = %v", err)
	}
	return chain
}

func phoneBoundaries() []identity.LogPosition {
	return []identity.LogPosition{position(catalogLog(), 5, fill(0xa7)), position(shareLog(), 3, fill(0xb8))}
}

func TestRevokeDevice_RoundTripsBoundariesThroughBytes(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	chain := m.revokeSecondAt(t, phoneBoundaries())

	parsed, err := identity.ParseChain(chain.Bytes())
	if err != nil {
		t.Fatalf("ParseChain() = %v", err)
	}
	if !bytes.Equal(parsed.Bytes(), chain.Bytes()) {
		t.Error("the parsed chain differs from the revoked chain")
	}
	got, ok := parsed.GetRoster().GetBoundaries(m.second.Public().Sign)
	if !ok || !slices.EqualFunc(got, phoneBoundaries(), isSamePosition) {
		t.Errorf("GetBoundaries() = %+v, %v, want %+v, true", got, ok, phoneBoundaries())
	}
}

func TestRevokeDevice_RoundTripsARevokeWithoutBoundaries(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	chain := m.revokeSecondAt(t, nil)

	parsed, err := identity.ParseChain(chain.Bytes())
	if err != nil {
		t.Fatalf("ParseChain() = %v", err)
	}
	if !bytes.Equal(parsed.Bytes(), chain.Bytes()) {
		t.Error("the parsed chain differs from the revoked chain")
	}
	if got, ok := parsed.GetRoster().GetBoundaries(m.second.Public().Sign); !ok || len(got) != 0 {
		t.Errorf("GetBoundaries() = %+v, %v, want none, true", got, ok)
	}
}

func TestRevokeDevice_SortsBoundariesByLogWithoutChangingTheCallerSlice(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	given := []identity.LogPosition{position(shareLog(), 3, fill(0xb8)), position(catalogLog(), 5, fill(0xa7))}
	chain := m.revokeSecondAt(t, given)

	got, _ := chain.GetRoster().GetBoundaries(m.second.Public().Sign)
	if !slices.EqualFunc(got, phoneBoundaries(), isSamePosition) {
		t.Errorf("GetBoundaries() = %+v, want the catalog first", got)
	}
	if !bytes.Equal(given[0].Log, shareLog()) {
		t.Error("RevokeDevice reordered the slice of the caller")
	}
}

func TestRevokeDevice_RefusesAMalformedBoundary(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	cases := map[string][]identity.LogPosition{
		"an empty log id":      {position(nil, 1, fill(0x01))},
		"a log id of 33 bytes": {position(bytes.Repeat([]byte{0x02}, 33), 1, fill(0x01))},
		"version 0":            {position(catalogLog(), 0, fill(0x01))},
		"the same log twice":   {position(catalogLog(), 4, fill(0x01)), position(catalogLog(), 5, fill(0x02))},
	}
	for name, boundaries := range cases {
		_, _, err := m.chain.RevokeDevice(m.first, m.firstKeys, m.second.Public().Sign, boundaries, rand.Reader, epoch().Add(time.Hour))
		if !errors.Is(err, identity.ErrMalformed) {
			t.Errorf("%s: error = %v, want ErrMalformed", name, err)
		}
	}
}

func TestRevokeDevice_AcceptsALogIDOf32Bytes(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	chain := m.revokeSecondAt(t, []identity.LogPosition{position(bytes.Repeat([]byte{0x02}, 32), 1, fill(0x01))})
	if got, _ := chain.GetRoster().GetBoundaries(m.second.Public().Sign); len(got) != 1 {
		t.Errorf("GetBoundaries() = %+v, want one boundary", got)
	}
}

func TestParseChain_NamesABadSignatureWhenABoundaryChanges(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	b := m.revokeSecondAt(t, phoneBoundaries()).Bytes()
	for name, hash := range map[string][32]byte{"the catalog hash": fill(0xa7), "the share log hash": fill(0xb8)} {
		at := bytes.Index(b, hash[:])
		if at < 0 {
			t.Fatalf("%s is not in the chain bytes", name)
		}
		changed := bytes.Clone(b)
		changed[at] ^= 0x01
		if _, err := identity.ParseChain(changed); !errors.Is(err, identity.ErrBadSignature) {
			t.Errorf("%s changed: error = %v, want ErrBadSignature", name, err)
		}
	}
}

func TestGetBoundaries_ReturnsFalseForADeviceThatIsNotRevoked(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	chain := m.revokeSecondAt(t, phoneBoundaries())
	if _, ok := chain.GetRoster().GetBoundaries(m.first.Public().Sign); ok {
		t.Error("GetBoundaries() of an active device = true")
	}
	if _, ok := chain.GetRoster().GetBoundaries(newDeviceOf(t).Public().Sign); ok {
		t.Error("GetBoundaries() of an unknown key = true")
	}
}

func TestIsTrustedAt(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	chain := m.revokeSecondAt(t, phoneBoundaries())
	laptop, phone, stranger := m.first.Public().Sign, m.second.Public().Sign, newDeviceOf(t).Public().Sign
	cases := []struct {
		name string
		sign []byte
		at   identity.LogPosition
		want bool
	}{
		{"an active device in the catalog past the boundary", laptop, position(catalogLog(), 99, fill(0x11)), true},
		{"an active device in a log without a boundary", laptop, position(otherLog(), 1, fill(0x11)), true},
		{"the revoked device at version 1 of the catalog", phone, position(catalogLog(), 1, fill(0x11)), true},
		{"the revoked device below the catalog boundary", phone, position(catalogLog(), 4, fill(0x11)), true},
		{"the revoked device at the catalog boundary with its hash", phone, position(catalogLog(), 5, fill(0xa7)), true},
		{"the revoked device at the catalog boundary with another hash", phone, position(catalogLog(), 5, fill(0xb8)), false},
		{"the revoked device past the catalog boundary", phone, position(catalogLog(), 6, fill(0xa7)), false},
		{"the revoked device below the share log boundary", phone, position(shareLog(), 2, fill(0x11)), true},
		{"the revoked device at the share log boundary with its hash", phone, position(shareLog(), 3, fill(0xb8)), true},
		{"the revoked device at the share log boundary with the catalog hash", phone, position(shareLog(), 3, fill(0xa7)), false},
		{"the revoked device past the share log boundary", phone, position(shareLog(), 4, fill(0xb8)), false},
		{"the revoked device in a log without a boundary", phone, position(otherLog(), 1, fill(0x11)), false},
		{"an unknown key", stranger, position(catalogLog(), 1, fill(0x11)), false},
	}
	for _, c := range cases {
		if got := chain.GetRoster().IsTrustedAt(c.sign, c.at); got != c.want {
			t.Errorf("%s: IsTrustedAt() = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestIsTrustedAt_TrustsNoEntryOfADeviceRevokedWithoutBoundaries(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	chain := m.revokeSecondAt(t, nil)
	laptop, phone := m.first.Public().Sign, m.second.Public().Sign
	for _, at := range []identity.LogPosition{position(catalogLog(), 1, fill(0x11)), position(shareLog(), 1, fill(0x11))} {
		if chain.GetRoster().IsTrustedAt(phone, at) {
			t.Errorf("IsTrustedAt(the revoked device, %x v%d) = true", at.Log, at.Version)
		}
		if !chain.GetRoster().IsTrustedAt(laptop, at) {
			t.Errorf("IsTrustedAt(the active device, %x v%d) = false", at.Log, at.Version)
		}
	}
}

func TestIsTrustedAt_TrustsEveryDeviceOfAChainWithoutARevoke(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	for _, sign := range [][]byte{m.first.Public().Sign, m.second.Public().Sign} {
		if !m.chain.GetRoster().IsTrustedAt(sign, position(catalogLog(), 7, fill(0x11))) {
			t.Errorf("IsTrustedAt(%x) = false on a chain without a revoke", sign[:4])
		}
	}
}

func isSamePosition(a, b identity.LogPosition) bool {
	return bytes.Equal(a.Log, b.Log) && a.Version == b.Version && a.Hash == b.Hash
}
