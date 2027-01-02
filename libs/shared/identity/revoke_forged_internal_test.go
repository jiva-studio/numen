package identity

import (
	"crypto/rand"
	"errors"
	"slices"
	"testing"
	"time"
)

type forgery struct {
	signer  DeviceKey
	chain   Chain
	revoked DevicePublicKey
	other   DeviceKey
	keys    AccountKeys
}

func newForgery(tb testing.TB) forgery {
	tb.Helper()
	recovery, err := newRecoveryKey([32]byte{1}, [32]byte{2})
	if err != nil {
		tb.Fatal(err)
	}
	keys, err := NewAccountKeys(rand.Reader)
	if err != nil {
		tb.Fatal(err)
	}
	chain, err := NewChain(recovery, keys, time.Unix(1_700_000_000, 0))
	if err != nil {
		tb.Fatal(err)
	}
	var devices [3]DeviceKey
	for i := range devices {
		if devices[i], err = NewDeviceKey(rand.Reader); err != nil {
			tb.Fatal(err)
		}
		if chain, err = chain.AppendDevice(recovery, devices[i].Public(), "Device", time.Unix(1_700_000_000, 0)); err != nil {
			tb.Fatal(err)
		}
	}
	revoked, _, err := chain.RevokeDevice(devices[0], keys, devices[2].Public().Sign, nil, rand.Reader, time.Unix(1_700_000_100, 0))
	if err != nil {
		tb.Fatalf("RevokeDevice() = %v", err)
	}
	return forgery{signer: devices[0], chain: revoked, revoked: devices[2].Public(), other: devices[1], keys: keys}
}

func (f forgery) resign(change func(*Entry)) Chain {
	entries := slices.Clone(f.chain.entries)
	last := entries[len(entries)-1]
	revoke := *last.Revoke
	last.Revoke = &revoke
	change(&last)
	entries[len(entries)-1] = last
	entries.sign(len(entries)-1, f.signer)
	return Chain{entries: entries}
}

func (f forgery) newOtherState(tb testing.TB) State {
	tb.Helper()
	wrapped, err := f.keys.WrapForDevice(f.other.Public())
	if err != nil {
		tb.Fatal(err)
	}
	state, err := NewState(Record{Device: f.other, Wrapped: wrapped}, Chain{entries: f.chain.entries[:len(f.chain.entries)-1]})
	if err != nil {
		tb.Fatal(err)
	}
	return state
}

func TestRoster_RefusesIncompleteDeviceEntries(t *testing.T) {
	t.Parallel()
	f := newForgery(t)
	devices := f.chain.GetRoster().devices
	device := f.other.Public()
	short := device
	short.Sign = short.Sign[:len(short.Sign)-1]
	tests := []struct {
		name  string
		entry Entry
		want  error
	}{
		{"missing addition", Entry{Kind: KindAddDevice}, ErrMalformed},
		{"missing revocation", Entry{Kind: KindRevokeDevice}, ErrMalformed},
		{"control character in name", Entry{Kind: KindAddDevice, AddDevice: &AddDevice{Device: device, Name: "Phone\n"}}, ErrDeviceName},
		{"short signing key", Entry{Kind: KindAddDevice, AddDevice: &AddDevice{Device: short, Name: "Phone"}}, ErrMalformed},
	}
	for _, tt := range tests {
		if err := devices.verify(tt.entry, len(f.chain.entries)); !errors.Is(err, tt.want) {
			t.Errorf("%s: error = %v, want %v", tt.name, err, tt.want)
		}
	}
}

func TestIncompleteEntriesDoNotAddDevicesOrGrants(t *testing.T) {
	t.Parallel()
	f := newForgery(t)
	sign := f.other.Public().Sign
	chain := Chain{entries: entryLog{
		{Kind: KindGenesis},
		{Kind: KindAddDevice},
		{Kind: KindRevokeDevice},
		{Kind: KindRotateKeys},
	}}
	if err := chain.Verify(); !errors.Is(err, ErrMalformed) {
		t.Errorf("missing genesis: error = %v, want ErrMalformed", err)
	}
	if chain.Root().Sign != nil {
		t.Error("the incomplete genesis supplied a root")
	}
	roster := chain.GetRoster()
	if len(roster.ListActive()) != 0 || len(roster.ListRevoked()) != 0 ||
		len(roster.ListDeviceAdditions()) != 0 || roster.IsAddedByRestore(sign) {
		t.Error("an incomplete entry contributed a device")
	}
	if _, ok := roster.GetBoundaries(sign); ok || len(roster.GetRevokedSince(Chain{})) != 0 {
		t.Error("an incomplete entry revoked a device")
	}
	history := chain.GetKeyHistory()
	if history.AccountBoxKey() != [32]byte{} || history.HasAccountBoxKey([32]byte{}) || len(history.WrappedForRecovery().Bytes()) != 0 {
		t.Error("the incomplete genesis supplied account keys")
	}
	if history.getKeyEpoch(sign) != 0 || history.getKeyIndex(sign) != -1 {
		t.Error("an incomplete entry granted keys")
	}
}

func TestGenesisRequiresACompleteSignerAndRecoveryKey(t *testing.T) {
	t.Parallel()
	f := newForgery(t)
	genesis := f.chain.entries[0]
	short := genesis
	short.Signer = short.Signer[:len(short.Signer)-1]
	if (entryLog{short}).hasValidSignature(0) {
		t.Error("a truncated signer verified")
	}
	recovery, err := newRecoveryKey([32]byte{1}, [32]byte{2})
	if err != nil {
		t.Fatal(err)
	}
	invalid := *genesis.Genesis
	invalid.Recovery.Box = [32]byte{}
	genesis.Genesis = &invalid
	entries := entryLog{genesis}
	entries.sign(0, recovery)
	if err := (Chain{entries: entries}).Verify(); !errors.Is(err, ErrMalformed) {
		t.Errorf("invalid recovery key: error = %v, want ErrMalformed", err)
	}
}

func TestHistoryHasNoBoxOutsideRecordedEpochs(t *testing.T) {
	t.Parallel()
	f := newForgery(t)
	history := f.chain.GetKeyHistory()
	if got := history.getAccountBox(0); got != f.keys.BoxPublicKey() {
		t.Error("epoch zero lost its account box")
	}
	if got := history.getAccountBox(2); got != [32]byte{} {
		t.Error("a future epoch has an account box")
	}
	if got := (KeyHistory{}).getAccountBox(0); got != [32]byte{} {
		t.Error("the empty history has an account box")
	}
	if got := (Chain{entries: entryLog{{Kind: KindGenesis}}}).GetKeyHistory().getAccountBox(0); got != [32]byte{} {
		t.Error("an incomplete genesis supplied an account box")
	}
}

func TestPreviousKeysRejectTruncatedRecords(t *testing.T) {
	t.Parallel()
	for _, size := range []int{0, previousKeysSize - 1, previousKeysSize + 1} {
		box, previous, err := openPreviousKeys([32]byte{}, 1, make([]byte, size))
		if !errors.Is(err, ErrUnwrap) || box != [32]byte{} || previous != [32]byte{} {
			t.Errorf("record of %d bytes: error = %v, want ErrUnwrap and no keys", size, err)
		}
	}
}

func TestRoster_RefusesMalformedRotationEntries(t *testing.T) {
	t.Parallel()
	f := newForgery(t)
	devices := f.chain.GetRoster().devices
	tests := []struct {
		name   string
		revoke *Revoke
		want   error
	}{
		{"missing rotation", nil, ErrMalformed},
		{"device to remove", &Revoke{Device: f.other.Public().Sign}, ErrMalformed},
		{"log boundary", &Revoke{Boundaries: []LogPosition{{Log: []byte("notes"), Version: 1}}}, ErrMalformed},
		{"repeated epoch", &Revoke{Epoch: devices.epoch}, ErrBrokenLink},
	}
	for _, tt := range tests {
		entry := Entry{Kind: KindRotateKeys, Signer: devices.root, Revoke: tt.revoke}
		if err := devices.verify(entry, len(f.chain.entries)); !errors.Is(err, tt.want) {
			t.Errorf("%s: error = %v, want %v", tt.name, err, tt.want)
		}
	}
}

func TestVerify_RefusesARotationSignedByADevice(t *testing.T) {
	t.Parallel()
	f := newForgery(t)
	chain := f.resign(func(e *Entry) {
		e.Kind = KindRotateKeys
		e.Revoke.Device = nil
	})
	if err := chain.Verify(); !errors.Is(err, ErrUnknownSigner) {
		t.Errorf("Verify() error = %v, want ErrUnknownSigner", err)
	}
}

func TestVerify_RefusesARevokeThatDoesNotRaiseTheEpochByOne(t *testing.T) {
	t.Parallel()
	f := newForgery(t)
	for _, epoch := range []uint32{0, 2, 7} {
		chain := f.resign(func(e *Entry) { e.Revoke.Epoch = epoch })
		if err := chain.Verify(); !errors.Is(err, ErrBrokenLink) {
			t.Errorf("epoch %d: error = %v, want ErrBrokenLink", epoch, err)
		}
	}
}

func TestVerify_RefusesARevokeWhoseWrappedSetIsNotTheActiveDevices(t *testing.T) {
	t.Parallel()
	f := newForgery(t)
	cases := map[string]func(*Entry){
		"short device payload": func(e *Entry) {
			e.Revoke.Wrapped = slices.Clone(e.Revoke.Wrapped)
			e.Revoke.Wrapped[0].Wrapped.sealed = e.Revoke.Wrapped[0].Wrapped.sealed[:wrappedSize-1]
		},
		"a device missing": func(e *Entry) { e.Revoke.Wrapped = e.Revoke.Wrapped[:1] },
		"a device twice":   func(e *Entry) { e.Revoke.Wrapped = []DeviceWrap{e.Revoke.Wrapped[0], e.Revoke.Wrapped[0]} },
		"the revoked device included": func(e *Entry) {
			e.Revoke.Wrapped = append(slices.Clone(e.Revoke.Wrapped), DeviceWrap{Device: f.revoked.Sign, Wrapped: e.Revoke.Wrapped[0].Wrapped})
		},
		"another order": func(e *Entry) { slices.Reverse(e.Revoke.Wrapped) },
	}
	for name, change := range cases {
		if err := f.resign(change).Verify(); !errors.Is(err, ErrWrappedSet) {
			t.Errorf("%s: error = %v, want ErrWrappedSet", name, err)
		}
	}
}

func TestVerify_RefusesIncompleteRecoveryDataInARevoke(t *testing.T) {
	t.Parallel()
	f := newForgery(t)
	cases := map[string]func(*Entry){
		"short recovery payload": func(e *Entry) {
			e.Revoke.WrappedForRecovery.sealed = e.Revoke.WrappedForRecovery.sealed[:wrappedSize-1]
		},
		"short key history": func(e *Entry) {
			e.Revoke.PreviousKeys = e.Revoke.PreviousKeys[:previousKeysSize-1]
		},
	}
	for name, change := range cases {
		if err := f.resign(change).Verify(); !errors.Is(err, ErrMalformed) {
			t.Errorf("%s: error = %v, want ErrMalformed", name, err)
		}
	}
}

func TestAdopt_RejectsARevokeWhoseAccountBoxIsNotTheOneWrappedForTheDevice(t *testing.T) {
	t.Parallel()
	f := newForgery(t)
	state := f.newOtherState(t)
	forged := f.resign(func(e *Entry) { e.Revoke.AccountBox = [32]byte{9} })

	if _, err := state.Adopt(forged); !errors.Is(err, ErrWrapMismatch) {
		t.Errorf("Adopt() = %v, want ErrWrapMismatch", err)
	}
}

func TestAdopt_RevokeWithUnsealedKeyHistoryRejected(t *testing.T) {
	t.Parallel()
	f := newForgery(t)
	state := f.newOtherState(t)
	forged := f.resign(func(e *Entry) { e.Revoke.PreviousKeys = make([]byte, previousKeysSize) })

	if _, err := state.Adopt(forged); !errors.Is(err, ErrWrapMismatch) || !errors.Is(err, ErrUnwrap) {
		t.Errorf("Adopt() = %v, want ErrWrapMismatch with ErrUnwrap", err)
	}
}

func TestAdoptRejectsAnUnreadableDeviceGrant(t *testing.T) {
	t.Parallel()
	f := newForgery(t)
	state := f.newOtherState(t)
	chain := f.resign(func(e *Entry) {
		e.Revoke.Wrapped = slices.Clone(e.Revoke.Wrapped)
		e.Revoke.Wrapped[1].Wrapped = WrappedAccountKeys{sealed: make([]byte, wrappedSize)}
	})
	if _, err := state.Adopt(chain); !errors.Is(err, ErrWrapMismatch) || !errors.Is(err, ErrUnwrap) {
		t.Errorf("Adopt() = %v, want ErrWrapMismatch with ErrUnwrap", err)
	}
}

func TestAdopt_AcceptsTheRevokeThatTheForgeryStartsFrom(t *testing.T) {
	t.Parallel()
	f := newForgery(t)
	state := f.newOtherState(t)

	if _, err := state.Adopt(f.chain); err != nil {
		t.Errorf("Adopt() = %v, want the honest revoke adopted", err)
	}
}

func TestAdopt_RejectsARevokeWhoseKeyHistoryHasAnotherBoxThanTheEpochBefore(t *testing.T) {
	t.Parallel()
	f := newForgery(t)
	state := f.newOtherState(t)
	stranger, err := NewAccountKeys(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	last := f.chain.entries[len(f.chain.entries)-1].Time
	base := Chain{entries: f.chain.entries[:len(f.chain.entries)-1]}

	forged, _, err := base.RevokeDevice(f.signer, stranger, f.revoked.Sign, nil, rand.Reader, last.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}

	if _, err := state.Adopt(forged); !errors.Is(err, ErrWrapMismatch) || !errors.Is(err, ErrUnwrap) {
		t.Errorf("Adopt() = %v, want ErrWrapMismatch with ErrUnwrap", err)
	}
}
