package identity_test

import (
	"bytes"
	"crypto/rand"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/identity"
)

const revokeContext = "numen-sync/catalog/v1"

// team is an account whose chain lists two devices, both holding the keys of epoch 0.
type team struct {
	account
	first, second identity.DeviceKey
	firstKeys     identity.AccountKeys
}

func newTeam(tb testing.TB) team {
	tb.Helper()
	a := newChainOf(tb)
	first, second := newDeviceOf(tb), newDeviceOf(tb)
	chain := a.chain
	var err error
	if chain, err = appended(chain, a.recovery, first.Public(), "Laptop", epoch()); err != nil {
		tb.Fatal(err)
	}
	if chain, err = appended(chain, first, second.Public(), "Phone", epoch().Add(time.Minute)); err != nil {
		tb.Fatal(err)
	}
	a.chain = chain
	wrapped, err := a.keys.WrapForDevice(first.Public())
	if err != nil {
		tb.Fatal(err)
	}
	firstKeys, err := first.UnwrapAccountKeys(wrapped)
	if err != nil {
		tb.Fatal(err)
	}
	return team{account: a, first: first, second: second, firstKeys: firstKeys}
}

func newChainOf(tb testing.TB) account {
	tb.Helper()
	recovery, err := parseWordsOf(tb).DeriveRecoveryKey()
	if err != nil {
		tb.Fatal(err)
	}
	keys, err := identity.NewAccountKeys(rand.Reader)
	if err != nil {
		tb.Fatal(err)
	}
	chain, err := identity.NewChain(recovery, keys, epoch())
	if err != nil {
		tb.Fatal(err)
	}
	return account{recovery: recovery, keys: keys, chain: chain}
}

func parseWordsOf(tb testing.TB) identity.RecoveryWords {
	tb.Helper()
	words, err := identity.ParseRecoveryWords(strings.Fields(bip39Vectors()[0].words))
	if err != nil {
		tb.Fatal(err)
	}
	return words
}

func newDeviceOf(tb testing.TB) identity.DeviceKey {
	tb.Helper()
	device, err := identity.NewDeviceKey(rand.Reader)
	if err != nil {
		tb.Fatal(err)
	}
	return device
}

func (m team) revokeSecond(tb testing.TB) (identity.Chain, identity.AccountKeys) {
	tb.Helper()
	chain, keys, err := m.chain.RevokeDevice(m.first, m.firstKeys, m.second.Public().Sign, nil, rand.Reader, epoch().Add(time.Hour))
	if err != nil {
		tb.Fatalf("RevokeDevice() = %v", err)
	}
	return chain, keys
}

func TestRevokeDevice_RemovesTheDeviceFromTheActiveListAndKeepsItInTheRevokedList(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	chain, _ := m.revokeSecond(t)
	if err := chain.Verify(); err != nil {
		t.Fatalf("Verify() = %v", err)
	}
	active, revoked := chain.GetRoster().ListActive(), chain.GetRoster().ListRevoked()
	if len(active) != 1 || active[0].Name != "Laptop" {
		t.Errorf("ListDevices() = %+v, want the laptop only", active)
	}
	if len(revoked) != 1 || revoked[0].Name != "Phone" {
		t.Errorf("ListRevokedDevices() = %+v, want the phone", revoked)
	}
	if chain.GetRoster().IsActive(m.second.Public().Sign) || !chain.GetRoster().IsKnown(m.second.Public().Sign) {
		t.Error("a revoked device is active or no longer known")
	}
	if !chain.GetRoster().IsActive(m.first.Public().Sign) {
		t.Error("the signer is not active")
	}
}

func TestRevokeDevice_DoesNotChangeTheChainItIsCalledOn(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	before := m.chain.Bytes()
	m.revokeSecond(t)
	if !bytes.Equal(m.chain.Bytes(), before) || m.chain.GetKeyHistory().Epoch() != 0 {
		t.Error("RevokeDevice changed the receiver")
	}
}

func TestRevokeDevice_MakesNewKeysForTheNextEpoch(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	chain, keys := m.revokeSecond(t)
	if chain.GetKeyHistory().Epoch() != 1 || keys.Epoch() != 1 {
		t.Errorf("chain epoch = %d, keys epoch = %d, want 1 and 1", chain.GetKeyHistory().Epoch(), keys.Epoch())
	}
	if keys.BoxPublicKey() == m.keys.BoxPublicKey() || chain.GetKeyHistory().AccountBoxKey() != keys.BoxPublicKey() {
		t.Error("the account box key did not change, or the chain does not hold the new one")
	}
}

func TestRevokeDevice_WrapsTheNewKeysForTheRemainingDeviceAndTheRecoveryKeyOnly(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	chain, keys := m.revokeSecond(t)

	wrapped, ok := chain.GetKeyHistory().GetWrappedFor(m.first.Public().Sign)
	if !ok {
		t.Fatal("the remaining device has no wrapped keys")
	}
	opened, err := m.first.UnwrapAccountKeys(wrapped)
	if err != nil || opened.BoxPublicKey() != keys.BoxPublicKey() {
		t.Errorf("the remaining device cannot open the new keys: %v", err)
	}
	if _, ok := chain.GetKeyHistory().GetWrappedFor(m.second.Public().Sign); ok {
		t.Error("the revoked device has wrapped keys of the new epoch")
	}
	recovered, err := m.recovery.UnwrapAccountKeys(chain.GetKeyHistory().WrappedForRecovery())
	if err != nil || recovered.BoxPublicKey() != keys.BoxPublicKey() {
		t.Errorf("the recovery key does not open the latest keys: %v", err)
	}
}

func TestRevokeDevice_RoundTripsThroughBytes(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	chain, _ := m.revokeSecond(t)
	parsed, err := identity.ParseChain(chain.Bytes())
	if err != nil {
		t.Fatalf("ParseChain() = %v", err)
	}
	if !bytes.Equal(parsed.Bytes(), chain.Bytes()) || parsed.GetKeyHistory().Epoch() != 1 || len(parsed.GetRoster().ListRevoked()) != 1 {
		t.Error("the parsed chain differs from the revoked chain")
	}
}

func TestRevokeDevice_RequiresAnAccountGenesis(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	var empty identity.Chain
	_, _, err := empty.RevokeDevice(m.first, m.firstKeys, m.second.Public().Sign, nil, rand.Reader, epoch())
	if !errors.Is(err, identity.ErrMalformed) {
		t.Errorf("RevokeDevice() error = %v, want ErrMalformed", err)
	}
}

func TestRevokeDevice_ReportsTheRandomSourceFailure(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	broken := errors.New("no entropy")
	_, _, err := m.chain.RevokeDevice(m.first, m.firstKeys, m.second.Public().Sign, nil, failingReader{err: broken}, epoch())
	if !errors.Is(err, broken) {
		t.Errorf("RevokeDevice() error = %v, want the reader failure", err)
	}
	short := bytes.NewReader(make([]byte, 65))
	chain, _, err := m.chain.RevokeDevice(m.first, m.firstKeys, m.second.Public().Sign, nil, short, epoch())
	if !errors.Is(err, io.ErrUnexpectedEOF) || chain.Len() != 0 {
		t.Errorf("short nonce: error = %v, chain length = %d, want io.ErrUnexpectedEOF and an empty chain", err, chain.Len())
	}
}

func TestRevokeDevice_RefusesToRevokeTheSigner(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	if _, _, err := m.chain.RevokeDevice(m.first, m.firstKeys, m.first.Public().Sign, nil, rand.Reader, epoch().Add(10*time.Hour)); !errors.Is(err, identity.ErrSelfRevoke) {
		t.Errorf("error = %v, want ErrSelfRevoke", err)
	}
}

func TestRevokeDevice_RefusesADeviceThatIsNotActive(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	chain, keys := m.revokeSecond(t)
	if _, _, err := chain.RevokeDevice(m.first, keys, m.second.Public().Sign, nil, rand.Reader, epoch().Add(10*time.Hour)); !errors.Is(err, identity.ErrUnknownDevice) {
		t.Errorf("a revoked device: error = %v, want ErrUnknownDevice", err)
	}
	stranger := newDeviceOf(t)
	if _, _, err := m.chain.RevokeDevice(m.first, m.firstKeys, stranger.Public().Sign, nil, rand.Reader, epoch().Add(10*time.Hour)); !errors.Is(err, identity.ErrUnknownDevice) {
		t.Errorf("a stranger: error = %v, want ErrUnknownDevice", err)
	}
}

func TestRevokeDevice_AcceptsTheRecoveryKeyAsSigner(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	chain, _, err := m.chain.RevokeDevice(m.recovery, m.keys, m.second.Public().Sign, nil, rand.Reader, epoch().Add(10*time.Hour))
	if err != nil || len(chain.GetRoster().ListActive()) != 1 {
		t.Errorf("revoke by the recovery key: %v", err)
	}
}

func TestRevokeDevice_RefusesToSignWithoutAnActiveSigner(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	chain, keys := m.revokeSecond(t)
	if _, _, err := chain.RevokeDevice(m.second, keys, m.first.Public().Sign, nil, rand.Reader, epoch().Add(10*time.Hour)); !errors.Is(err, identity.ErrUnknownSigner) {
		t.Errorf("error = %v, want ErrUnknownSigner", err)
	}
}

func TestAppendDevice_RefusesAnEntryOfARevokedDevice(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	chain, _ := m.revokeSecond(t)
	if _, err := chain.AppendDevice(m.second, newDeviceOf(t).Public(), "Tablet", epoch().Add(10*time.Hour)); !errors.Is(err, identity.ErrUnknownSigner) {
		t.Errorf("error = %v, want ErrUnknownSigner", err)
	}
}

func TestAppendDevice_RefusesTheKeyOfARevokedDeviceAgain(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	chain, _ := m.revokeSecond(t)
	if _, err := chain.AppendDevice(m.first, m.second.Public(), "Phone again", epoch().Add(10*time.Hour)); !errors.Is(err, identity.ErrDuplicateDevice) {
		t.Errorf("error = %v, want ErrDuplicateDevice", err)
	}
}

func TestAppendDevice_RefusesAThirtyThirdActiveDevice(t *testing.T) {
	t.Parallel()
	if identity.MaxActiveDevices != 32 {
		t.Fatalf("MaxActiveDevices = %d, want 32", identity.MaxActiveDevices)
	}
	a := newChainOf(t)
	chain := a.chain
	var err error
	for i := range 32 {
		if chain, err = appended(chain, a.recovery, newDeviceOf(t).Public(), "Device", epoch().Add(time.Duration(i)*time.Second)); err != nil {
			t.Fatalf("device %d: %v", i+1, err)
		}
	}
	if _, err = appended(chain, a.recovery, newDeviceOf(t).Public(), "One too many", epoch().Add(10*time.Hour)); !errors.Is(err, identity.ErrTooManyDevices) {
		t.Errorf("error = %v, want ErrTooManyDevices", err)
	}
}

func TestChain_CountsEpochsAndOpensTheKeyHistory(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	oldSealed, err := m.firstKeys.SealForPlugin(rand.Reader, sealPluginID, []byte(revokeContext), []byte("eggs"))
	if err != nil {
		t.Fatal(err)
	}
	chain, keys := m.revokeSecond(t)
	intermediate, err := keys.SealForPlugin(rand.Reader, sealPluginID, []byte(revokeContext), []byte("milk"))
	if err != nil {
		t.Fatal(err)
	}
	third := newDeviceOf(t)
	if chain, err = appended(chain, m.first, third.Public(), "Tablet", epoch().Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	chain, fresh, err := chain.RevokeDevice(m.first, keys, third.Public().Sign, nil, rand.Reader, epoch().Add(3*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if chain.GetKeyHistory().Epoch() != 2 {
		t.Fatalf("Epoch() = %d, want 2", chain.GetKeyHistory().Epoch())
	}
	own, ok := chain.GetKeyHistory().GetWrappedFor(m.first.Public().Sign)
	if !ok {
		t.Fatal("no wrapped keys for the remaining device")
	}
	latest, err := m.first.UnwrapAccountKeys(own)
	if err != nil {
		t.Fatal(err)
	}
	history, err := chain.GetKeyHistory().Open(latest)
	if err != nil {
		t.Fatalf("OpenKeyHistory() = %v", err)
	}
	if history.Epoch() != 2 {
		t.Errorf("Epoch() of the keys = %d, want 2", history.Epoch())
	}
	for name, account := range map[string]identity.AccountKeys{"after revocation": fresh, "after reopening": history} {
		for want, sealed := range map[string][]byte{"eggs": oldSealed, "milk": intermediate} {
			opened, err := account.OpenForPlugin(sealPluginID, []byte(revokeContext), sealed)
			if err != nil || string(opened) != want {
				t.Errorf("%s: opened = %q, error = %v, want %q", name, opened, err, want)
			}
		}
	}
	if _, err := latest.OpenForPlugin(sealPluginID, []byte(revokeContext), oldSealed); !errors.Is(err, identity.ErrUnwrap) {
		t.Errorf("keys without the history opened epoch 0: %v", err)
	}
}

func TestOpenKeyHistory_LetsADeviceLinkedAfterTheRevokeReadEveryEpoch(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	oldSealed, err := m.firstKeys.SealForPlugin(rand.Reader, sealPluginID, []byte(revokeContext), []byte("eggs"))
	if err != nil {
		t.Fatal(err)
	}
	chain, keys := m.revokeSecond(t)
	joiner := newDeviceOf(t)
	if chain, err = appended(chain, m.first, joiner.Public(), "Tablet", epoch().Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	wrapped, err := keys.WrapForDevice(joiner.Public())
	if err != nil {
		t.Fatal(err)
	}
	joinerKeys, err := joiner.UnwrapAccountKeys(wrapped)
	if err != nil {
		t.Fatal(err)
	}
	history, err := chain.GetKeyHistory().Open(joinerKeys)
	if err != nil {
		t.Fatalf("OpenKeyHistory() = %v", err)
	}
	opened, err := history.OpenForPlugin(sealPluginID, []byte(revokeContext), oldSealed)
	if err != nil || string(opened) != "eggs" {
		t.Errorf("the new device read %q, error = %v, want eggs", opened, err)
	}
}

func TestOpenKeyHistory_RefusesKeysThatAreNotOfTheLatestEpoch(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	chain, _ := m.revokeSecond(t)
	if _, err := chain.GetKeyHistory().Open(m.firstKeys); !errors.Is(err, identity.ErrUnwrap) {
		t.Errorf("error = %v, want ErrUnwrap", err)
	}
}

func TestRecoveryKey_OpensTheHistoryOfTheLatestChain(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	oldSealed, err := m.firstKeys.SealForPlugin(rand.Reader, sealPluginID, []byte(revokeContext), []byte("eggs"))
	if err != nil {
		t.Fatal(err)
	}
	chain, _ := m.revokeSecond(t)
	latest, err := m.recovery.UnwrapAccountKeys(chain.GetKeyHistory().WrappedForRecovery())
	if err != nil {
		t.Fatal(err)
	}
	history, err := chain.GetKeyHistory().Open(latest)
	if err != nil {
		t.Fatal(err)
	}
	if opened, err := history.OpenForPlugin(sealPluginID, []byte(revokeContext), oldSealed); err != nil || string(opened) != "eggs" {
		t.Errorf("the words did not open epoch 0: %q, %v", opened, err)
	}
}

func TestRevokedSince_NamesTheDevicesRevokedAfterAPrefix(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	chain, _ := m.revokeSecond(t)
	revoked := chain.GetRoster().GetRevokedSince(m.chain)
	if len(revoked) != 1 || !bytes.Equal(revoked[0], m.second.Public().Sign) {
		t.Errorf("GetRevokedSince() = %x, want the key of the phone", revoked)
	}
	if got := chain.GetRoster().GetRevokedSince(chain); len(got) != 0 {
		t.Errorf("GetRevokedSince(itself) = %x, want none", got)
	}
}

func TestChain_StaysAtEpochZeroWithoutARevoke(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	if m.chain.GetKeyHistory().Epoch() != 0 || len(m.chain.GetRoster().ListRevoked()) != 0 || m.firstKeys.Epoch() != 0 {
		t.Error("a chain without a revoke is not at epoch 0")
	}
}

func TestHasAccountBoxKey_IsTrueForTheBoxOfEachEpochOnly(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	before := m.chain.GetKeyHistory().AccountBoxKey()
	chain, keys := m.revokeSecond(t)
	stranger, err := identity.NewAccountKeys(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	if !chain.GetKeyHistory().HasAccountBoxKey(before) || !chain.GetKeyHistory().HasAccountBoxKey(keys.BoxPublicKey()) {
		t.Error("the chain does not hold the box of the epoch before the revoke and the box after it")
	}
	if chain.GetKeyHistory().HasAccountBoxKey(stranger.BoxPublicKey()) {
		t.Error("the chain holds the box of another account")
	}
}

func TestIsSignedSince_NamesOnlyTheSignersOfTheEntriesAfterAPrefix(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	chain, _ := m.revokeSecond(t)

	if !chain.IsSignedSince(m.chain, m.first.Public().Sign) {
		t.Error("the laptop signed the revoke after the prefix, IsSignedSince() = false")
	}
	if chain.IsSignedSince(m.chain, m.second.Public().Sign) {
		t.Error("the phone signed no entry after the prefix, IsSignedSince() = true")
	}
	if chain.IsSignedSince(chain, m.first.Public().Sign) {
		t.Error("no entry follows the chain itself, IsSignedSince() = true")
	}
}
