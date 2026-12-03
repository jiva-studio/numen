package trust_test

import (
	"bytes"
	"crypto/rand"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/trust"
)

func TestNewAuthors_TrustsOnlyTheDevicesThatRemainAfterARevoke(t *testing.T) {
	t.Parallel()
	words, err := identity.NewRecoveryWords(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	recovery, err := words.DeriveRecoveryKey()
	if err != nil {
		t.Fatal(err)
	}
	keys, err := identity.NewAccountKeys(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	chain, err := identity.NewChain(recovery, keys, time.Unix(1_700_000_000, 0))
	if err != nil {
		t.Fatal(err)
	}
	laptop, err := identity.NewDeviceKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if chain, err = chain.AppendDevice(recovery, laptop.Public(), "Laptop", time.Unix(1_700_000_100, 0)); err != nil {
		t.Fatal(err)
	}
	phone, err := identity.NewDeviceKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if chain, err = chain.AppendDevice(laptop, phone.Public(), "Phone", time.Unix(1_700_000_200, 0)); err != nil {
		t.Fatal(err)
	}
	own := chain
	revoked, _, err := chain.RevokeDevice(laptop, keys, phone.Public().Sign, nil, rand.Reader, time.Unix(1_700_000_300, 0))
	if err != nil {
		t.Fatal(err)
	}

	authors, err := trust.NewAuthors(own.Bytes(), revoked.Bytes())

	if err != nil || !authors.IsTrusted(laptop.Public().Sign) || authors.IsTrusted(phone.Public().Sign) {
		t.Errorf("laptop trusted = %v, phone trusted = %v, error = %v, want the laptop only", authors.IsTrusted(laptop.Public().Sign), authors.IsTrusted(phone.Public().Sign), err)
	}
}

type household struct {
	keys   identity.AccountKeys
	chain  identity.Chain
	laptop identity.DeviceKey
	phone  identity.DeviceKey
}

func newHousehold(t *testing.T) household {
	t.Helper()
	words, err := identity.NewRecoveryWords(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	recovery, err := words.DeriveRecoveryKey()
	if err != nil {
		t.Fatal(err)
	}
	keys, err := identity.NewAccountKeys(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	chain, err := identity.NewChain(recovery, keys, time.Unix(1_700_000_000, 0))
	if err != nil {
		t.Fatal(err)
	}
	laptop, err := identity.NewDeviceKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if chain, err = chain.AppendDevice(recovery, laptop.Public(), "Laptop", time.Unix(1_700_000_100, 0)); err != nil {
		t.Fatal(err)
	}
	phone, err := identity.NewDeviceKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if chain, err = chain.AppendDevice(laptop, phone.Public(), "Phone", time.Unix(1_700_000_200, 0)); err != nil {
		t.Fatal(err)
	}
	return household{keys: keys, chain: chain, laptop: laptop, phone: phone}
}

func (h household) revokePhone(t *testing.T, boundaries []identity.LogPosition) trust.Authors {
	t.Helper()
	revoked, _, err := h.chain.RevokeDevice(h.laptop, h.keys, h.phone.Public().Sign, boundaries, rand.Reader, time.Unix(1_700_000_300, 0))
	if err != nil {
		t.Fatal(err)
	}
	authors, err := trust.NewAuthors(h.chain.Bytes(), revoked.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	return authors
}

func getCatalogLog() []byte { return []byte{0x01} }

func getShareLog(fill byte) []byte { return append([]byte{0x02}, bytes.Repeat([]byte{fill}, 16)...) }

func getHash(fill byte) [32]byte { return [32]byte(bytes.Repeat([]byte{fill}, 32)) }

func TestAuthors_IsTrustedAt_TrustsARevokedDeviceUpToTheBoundaryOfEachLog(t *testing.T) {
	t.Parallel()
	h := newHousehold(t)
	authors := h.revokePhone(t, []identity.LogPosition{
		{Log: getCatalogLog(), Version: 3, Hash: getHash(0xc3)},
		{Log: getShareLog(7), Version: 1, Hash: getHash(0x51)},
	})
	stranger, err := identity.NewDeviceKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	for name, one := range map[string]struct {
		key     []byte
		log     []byte
		version uint64
		id      [32]byte
		want    bool
	}{
		"an active device past every boundary":                    {h.laptop.Public().Sign, getCatalogLog(), 9, getHash(0x99), true},
		"the revoked device below the boundary":                   {h.phone.Public().Sign, getCatalogLog(), 2, getHash(0x22), true},
		"the revoked device at the boundary with its hash":        {h.phone.Public().Sign, getCatalogLog(), 3, getHash(0xc3), true},
		"the revoked device at the boundary with another hash":    {h.phone.Public().Sign, getCatalogLog(), 3, getHash(0xc4), false},
		"the revoked device past the boundary":                    {h.phone.Public().Sign, getCatalogLog(), 4, getHash(0x44), false},
		"the revoked device at the boundary of a share log":       {h.phone.Public().Sign, getShareLog(7), 1, getHash(0x51), true},
		"the revoked device past the boundary of a share log":     {h.phone.Public().Sign, getShareLog(7), 2, getHash(0x52), false},
		"the revoked device in a share log it has no boundary in": {h.phone.Public().Sign, getShareLog(8), 1, getHash(0x51), false},
		"a key that was never a device of the account":            {stranger.Public().Sign, getCatalogLog(), 1, getHash(0x11), false},
	} {
		if got := authors.IsTrustedAt(one.key, one.log, one.version, one.id); got != one.want {
			t.Errorf("%s: IsTrustedAt = %v, want %v", name, got, one.want)
		}
	}
}

func TestAuthors_IsTrustedAt_RefusesEveryEntryOfADeviceRevokedWithoutBoundaries(t *testing.T) {
	t.Parallel()
	h := newHousehold(t)
	authors := h.revokePhone(t, nil)

	if authors.IsTrustedAt(h.phone.Public().Sign, getCatalogLog(), 1, getHash(0x11)) {
		t.Error("the first catalog entry of a device revoked without boundaries is trusted, want refused")
	}
	if !authors.IsTrustedAt(h.laptop.Public().Sign, getCatalogLog(), 1, getHash(0x11)) {
		t.Error("the first catalog entry of the active laptop is refused, want trusted")
	}
}

func TestAuthors_IsTrusted_RefusesTheRevisionsOfADeviceRevokedWithBoundaries(t *testing.T) {
	t.Parallel()
	h := newHousehold(t)
	authors := h.revokePhone(t, []identity.LogPosition{{Log: getCatalogLog(), Version: 3, Hash: getHash(0xc3)}})

	if authors.IsTrusted(h.phone.Public().Sign) || !authors.IsTrusted(h.laptop.Public().Sign) {
		t.Errorf("phone trusted = %v, laptop trusted = %v, want the laptop only", authors.IsTrusted(h.phone.Public().Sign), authors.IsTrusted(h.laptop.Public().Sign))
	}
}

func TestNewStoredAuthors_TrustsTheDeviceThatTheOwnChainRevokesAndTheServerChainKeeps(t *testing.T) {
	t.Parallel()
	h := newHousehold(t)
	revoked, _, err := h.chain.RevokeDevice(h.laptop, h.keys, h.phone.Public().Sign, nil, rand.Reader, time.Unix(1_700_000_300, 0))
	if err != nil {
		t.Fatal(err)
	}

	authors, err := trust.NewStoredAuthors(revoked.Bytes(), h.chain.Bytes())

	if err != nil || !authors.IsTrusted(h.phone.Public().Sign) || !authors.IsTrusted(h.laptop.Public().Sign) {
		t.Errorf("phone trusted = %v, laptop trusted = %v, error = %v, want both", authors.IsTrusted(h.phone.Public().Sign), authors.IsTrusted(h.laptop.Public().Sign), err)
	}
}

func TestNewStoredAuthors_RefusesTheChainOfAnotherAccount(t *testing.T) {
	t.Parallel()
	own, other := newHousehold(t), newHousehold(t)

	if _, err := trust.NewStoredAuthors(own.chain.Bytes(), other.chain.Bytes()); err == nil {
		t.Error("the chain of another account is trusted, want it refused")
	}
}
