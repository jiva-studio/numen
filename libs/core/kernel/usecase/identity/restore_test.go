package identity_test

import (
	"bytes"
	"crypto/rand"
	"errors"
	"maps"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/identity"
	identitylib "github.com/jiva-studio/numen/libs/shared/identity"
)

func getOtherWords() []string {
	return strings.Fields("abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about")
}

type restoreKit struct {
	deps     identity.Deps
	keys     *fakeKeyStore
	chains   *fakeChainStore
	clock    *testsupport.ManualClock
	get      *identity.GetIdentity
	create   *identity.SeededCreate
	public   *identity.GetPublicIdentity
	start    *identity.StartRestore
	pending  *identity.GetPendingRestore
	sign     *identity.SignAsRecovery
	complete *identity.CompleteRestore
	stored   *identity.StoredIdentity
	saveKit  *identity.SaveRecoveryKit
	saver    *fakeKitSaver
	startKit *identity.StartRestoreFromKit
	seal     *identity.SealData
	open     *identity.OpenData
}

func newRestoreKit(tb testing.TB, name string) restoreKit {
	tb.Helper()
	keys := newFakeKeyStore()
	clock := testsupport.NewClockAt(getNow())
	chains := &fakeChainStore{}
	deps := identity.NewDeps(keys, fakeNames{name: name}, clock, testsupport.GetMachineEntropy()).WithChains(chains)
	saver := &fakeKitSaver{}
	return restoreKit{
		deps: deps, keys: keys, chains: chains, clock: clock, saver: saver,
		get:      identity.NewGetIdentity(deps),
		create:   identity.NewSeededCreate(deps),
		public:   identity.NewGetPublicIdentity(deps),
		start:    identity.NewStartRestore(deps),
		pending:  identity.NewGetPendingRestore(deps),
		sign:     identity.NewSignAsRecovery(deps),
		complete: identity.NewCompleteRestore(deps),
		stored:   identity.NewStoredIdentity(deps),
		saveKit:  identity.NewSaveRecoveryKit(deps, saver),
		startKit: identity.NewStartRestoreFromKit(deps),
		seal:     identity.NewSealData(deps),
		open:     identity.NewOpenData(deps),
	}
}

func (k restoreKit) getChain(tb testing.TB) []byte {
	tb.Helper()
	public, err := k.public.Execute(tb.Context())
	if err != nil {
		tb.Fatal(err)
	}
	return public.Chain
}

func (k restoreKit) getRootSignKey(tb testing.TB, words []string) []byte {
	tb.Helper()
	parsed, err := identitylib.ParseRecoveryWords(words)
	if err != nil {
		tb.Fatal(err)
	}
	root, err := parsed.DeriveRecoveryKey()
	if err != nil {
		tb.Fatal(err)
	}
	return root.Public().Sign
}

func TestStartRestore_WritesTheIdentityOfTheWordsAtOnceWithNoPlugin(t *testing.T) {
	t.Parallel()
	k := newRestoreKit(t, "Phone")

	if err := k.start.Execute(t.Context(), getLegalWords(), "", true); err != nil {
		t.Fatal(err)
	}

	got, err := k.get.Execute(t.Context())
	if err != nil {
		t.Fatalf("GetIdentity() error = %v, want the restored identity at once", err)
	}
	if got.AccountFingerprint != accountOfWords(t, getLegalWords()) || got.DeviceName != "Phone" || !got.IsBackedUp || got.IsRevoked {
		t.Errorf("identity = %+v, want the account of the words, this device named Phone, backed up", got)
	}
	chain, err := identitylib.ParseChain(k.getChain(t))
	if err != nil || chain.Len() != 2 || len(chain.GetRoster().ListActive()) != 1 {
		t.Errorf("chain = %d entries with error %v, want a genesis and this device", chain.Len(), err)
	}
	pending, err := k.pending.Execute(t.Context())
	if err != nil || !pending.IsPending || !bytes.Equal(pending.RootSignKey, k.getRootSignKey(t, getLegalWords())) || len(pending.DeviceSignKey) != 32 {
		t.Errorf("pending = %+v, error = %v, want the join pending with the root key of the words", pending, err)
	}
	if _, isKept := k.keys.getPendingRestore(); !isKept {
		t.Error("the key store keeps nothing of the join")
	}
}

func TestStartRestore_WritesAnIdentityThatSignsSealsAndOpensWithNoPlugin(t *testing.T) {
	t.Parallel()
	k := newRestoreKit(t, "Phone")
	if err := k.start.Execute(t.Context(), getLegalWords(), "", true); err != nil {
		t.Fatal(err)
	}

	if _, err := identity.NewSignAsDevice(k.deps).Execute(t.Context(), syncPlugin, []byte("message")); err != nil {
		t.Errorf("SignAsDevice() error = %v, want a signature of the restored device", err)
	}
	sealed, err := k.seal.Execute(t.Context(), syncPlugin, []byte(sealContext), []byte("milk"))
	if err != nil {
		t.Fatalf("SealData() error = %v, want the data sealed", err)
	}
	plain, err := identity.NewOpenData(k.deps).Execute(t.Context(), syncPlugin, []byte(sealContext), sealed)
	if err != nil || string(plain) != "milk" {
		t.Errorf("OpenData() = %q, %v, want milk", plain, err)
	}
	state, err := identity.NewStoredIdentity(k.deps).ReadState(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	box, err := identitylib.SealToAccountBox(rand.Reader, state.Chain.GetKeyHistory().AccountBoxKey(), syncPlugin, []byte(sealContext), []byte("bread"))
	if err != nil {
		t.Fatal(err)
	}
	if opened, err := identity.NewOpenSealedBox(k.deps).Execute(t.Context(), syncPlugin, []byte(sealContext), box); err != nil || string(opened) != "bread" {
		t.Errorf("OpenSealedBox() = %q, %v, want bread", opened, err)
	}
}

func TestGetPendingRestore_ReportsNothingPendingBeforeAStart(t *testing.T) {
	t.Parallel()
	k := newRestoreKit(t, "Phone")

	pending, err := k.pending.Execute(t.Context())

	if err != nil || pending.IsPending || len(pending.RootSignKey) != 0 || len(pending.DeviceSignKey) != 0 {
		t.Errorf("pending = %+v, error = %v, want nothing pending and no keys", pending, err)
	}
}

func TestStartRestore_RefusesWordsThatAreNotValidAndNothingIsPending(t *testing.T) {
	t.Parallel()
	k := newRestoreKit(t, "Phone")

	for name, words := range map[string][]string{
		"eleven words":   getLegalWords()[:11],
		"a wrong word":   append(getLegalWords()[:11:11], "zoo"),
		"a wrong sum":    strings.Fields(strings.Repeat("abandon ", 12)),
		"no word":        nil,
		"thirteen words": append(getLegalWords(), "legal"),
	} {
		err := k.start.Execute(t.Context(), words, "", true)
		if !errors.Is(err, identitydomain.ErrInvalidWords) {
			t.Errorf("%s: error = %v, want ErrInvalidWords", name, err)
		}
		if pending, perr := k.pending.Execute(t.Context()); perr != nil || pending.IsPending {
			t.Errorf("%s: pending = %+v, error = %v, want nothing pending", name, pending, perr)
		}
	}
}

func TestStartRestore_RefusesWhenTheDeviceHasAnIdentityAndItStaysAsItWas(t *testing.T) {
	t.Parallel()
	k := newRestoreKit(t, "Phone")
	if _, err := k.create.Execute(t.Context(), getLegalWords()); err != nil {
		t.Fatal(err)
	}
	before := k.keys.snapshot()

	err := k.start.Execute(t.Context(), getOtherWords(), "", true)

	if !errors.Is(err, identitydomain.ErrIdentityExists) {
		t.Errorf("error = %v, want ErrIdentityExists", err)
	}
	if pending, perr := k.pending.Execute(t.Context()); perr != nil || pending.IsPending {
		t.Errorf("pending = %+v, error = %v, want nothing pending", pending, perr)
	}
	if after := k.keys.snapshot(); after[keyName] != before[keyName] {
		t.Error("the identity changed")
	}
}

func TestStartRestore_RefusesASecondRestoreOverTheRestoredIdentity(t *testing.T) {
	t.Parallel()
	k := newRestoreKit(t, "Phone")
	if err := k.start.Execute(t.Context(), getLegalWords(), "", true); err != nil {
		t.Fatal(err)
	}
	first, err := k.pending.Execute(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if err := k.start.Execute(t.Context(), getOtherWords(), "", true); !errors.Is(err, identitydomain.ErrIdentityExists) {
		t.Fatalf("error = %v, want ErrIdentityExists", err)
	}

	second, err := k.pending.Execute(t.Context())
	if err != nil || !bytes.Equal(second.RootSignKey, first.RootSignKey) || !bytes.Equal(second.DeviceSignKey, first.DeviceSignKey) {
		t.Errorf("pending = %+v, error = %v, want the join of the first restore", second, err)
	}
}

func TestSignAsRecovery_RefusesWhenNothingIsPending(t *testing.T) {
	t.Parallel()
	k := newRestoreKit(t, "Phone")

	signature, err := k.sign.Execute(t.Context(), syncPlugin, []byte("message"))

	if !errors.Is(err, identitydomain.ErrNoPendingRestore) || signature != nil {
		t.Errorf("signature = %x, error = %v, want nil and ErrNoPendingRestore", signature, err)
	}
}

func TestSignAsRecovery_SignsForThePluginWithTheRecoveryKeyOfThePendingWords(t *testing.T) {
	t.Parallel()
	k := newRestoreKit(t, "Phone")
	if err := k.start.Execute(t.Context(), getLegalWords(), "", true); err != nil {
		t.Fatal(err)
	}
	root := k.getRootSignKey(t, getLegalWords())

	signature, err := k.sign.Execute(t.Context(), syncPlugin, []byte("message"))
	if err != nil {
		t.Fatal(err)
	}

	if len(signature) != 64 || !identitylib.VerifyForRecovery(root, syncPlugin, []byte("message"), [64]byte(signature)) {
		t.Error("the signature does not verify for the plugin under the recovery key of the words")
	}
	if identitylib.VerifyForRecovery(root, "md.numen.tools.link", []byte("message"), [64]byte(signature)) {
		t.Error("the signature verifies for another plugin")
	}
	if identitylib.VerifyForPlugin(root, syncPlugin, []byte("message"), [64]byte(signature)) {
		t.Error("the signature verifies as the signature of a device for a plugin")
	}
	if identitylib.VerifyForRecovery(k.getRootSignKey(t, getOtherWords()), syncPlugin, []byte("message"), [64]byte(signature)) {
		t.Error("the signature verifies under the key of other words")
	}
}

func TestSignAsRecovery_SignsNothingForAnEmptyPluginID(t *testing.T) {
	t.Parallel()
	k := newRestoreKit(t, "Phone")
	if err := k.start.Execute(t.Context(), getLegalWords(), "", true); err != nil {
		t.Fatal(err)
	}

	if _, err := k.sign.Execute(t.Context(), "", []byte("message")); err == nil {
		t.Error("a signature was made with no plugin id")
	}
}

func TestCompleteRestore_JoinsTheAccountOfAnotherDeviceAndKeepsItsKeys(t *testing.T) {
	t.Parallel()
	first := newRestoreKit(t, "Desktop")
	created, err := first.create.Execute(t.Context(), getLegalWords())
	if err != nil {
		t.Fatal(err)
	}
	second := newRestoreKit(t, "Phone")
	if err := second.start.Execute(t.Context(), getLegalWords(), "", true); err != nil {
		t.Fatal(err)
	}
	pending, err := second.pending.Execute(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	written := second.keys.setCalled

	if err := second.complete.Execute(t.Context(), syncPlugin, first.getChain(t)); err != nil {
		t.Fatal(err)
	}

	got, err := second.get.Execute(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if got.AccountFingerprint != created.AccountFingerprint || got.DeviceFingerprint == created.DeviceFingerprint || got.DeviceName != "Phone" {
		t.Errorf("identity = %+v, want the account of the first device, a device of its own, named Phone", got)
	}
	if second.keys.setCalled-written != 2 {
		t.Errorf("the record and the chain length were written %d times by the join, want twice", second.keys.setCalled-written)
	}
	chain, err := identitylib.ParseChain(second.getChain(t))
	if err != nil {
		t.Fatalf("the chain of the restored device does not verify: %v", err)
	}
	firstChain, err := identitylib.ParseChain(first.getChain(t))
	if err != nil {
		t.Fatal(err)
	}
	devices := chain.GetRoster().ListActive()
	if !chain.IsExtensionOf(firstChain) || len(devices) != 2 || !bytes.Equal(devices[1].Public.Sign, pending.DeviceSignKey) {
		t.Errorf("devices = %d, want the chain of the first device extended by the pending device", len(devices))
	}
	if after, err := second.pending.Execute(t.Context()); err != nil || after.IsPending {
		t.Errorf("pending = %+v, error = %v, want nothing pending", after, err)
	}
}

func TestCompleteRestore_BothDevicesHaveTheSameKeysAfterTheFirstAppliesTheChain(t *testing.T) {
	t.Parallel()
	first := newRestoreKit(t, "Desktop")
	if _, err := first.create.Execute(t.Context(), getLegalWords()); err != nil {
		t.Fatal(err)
	}
	second := newRestoreKit(t, "Phone")
	if err := second.start.Execute(t.Context(), getLegalWords(), "", true); err != nil {
		t.Fatal(err)
	}
	if err := second.complete.Execute(t.Context(), syncPlugin, first.getChain(t)); err != nil {
		t.Fatal(err)
	}
	if err := adoptChain(t.Context(), first.stored, second.getChain(t)); err != nil {
		t.Fatal(err)
	}

	sealedByFirst, err := first.seal.Execute(t.Context(), syncPlugin, []byte(sealContext), []byte("catalog of the first"))
	if err != nil {
		t.Fatal(err)
	}
	sealedBySecond, err := second.seal.Execute(t.Context(), syncPlugin, []byte(sealContext), []byte("catalog of the second"))
	if err != nil {
		t.Fatal(err)
	}

	openedBySecond, err := second.open.Execute(t.Context(), syncPlugin, []byte(sealContext), sealedByFirst)
	if err != nil || string(openedBySecond) != "catalog of the first" {
		t.Errorf("the second device opened %q with error %v, want the text of the first", openedBySecond, err)
	}
	openedByFirst, err := first.open.Execute(t.Context(), syncPlugin, []byte(sealContext), sealedBySecond)
	if err != nil || string(openedByFirst) != "catalog of the second" {
		t.Errorf("the first device opened %q with error %v, want the text of the second", openedByFirst, err)
	}
}

func TestCompleteRestore_WithNoChainKeepsTheRestoredIdentity(t *testing.T) {
	t.Parallel()
	k := newRestoreKit(t, "Phone")
	if err := k.start.Execute(t.Context(), getLegalWords(), "", true); err != nil {
		t.Fatal(err)
	}
	restored, err := k.get.Execute(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	before := k.keys.snapshot()

	if err := k.complete.Execute(t.Context(), syncPlugin, nil); err != nil {
		t.Fatal(err)
	}

	got, err := k.get.Execute(t.Context())
	if err != nil || got.DeviceFingerprint != restored.DeviceFingerprint || got.AccountFingerprint != restored.AccountFingerprint || !maps.Equal(k.keys.snapshot(), before) {
		t.Errorf("identity = %+v, error = %v, want the restored identity %+v as it was", got, err, restored)
	}
	sealed, err := k.seal.Execute(t.Context(), syncPlugin, []byte(sealContext), []byte("milk"))
	if err != nil {
		t.Fatal(err)
	}
	if opened, err := k.open.Execute(t.Context(), syncPlugin, []byte(sealContext), sealed); err != nil || string(opened) != "milk" {
		t.Errorf("opened = %q, error = %v, want milk", opened, err)
	}
	if after, err := k.pending.Execute(t.Context()); err != nil || after.IsPending {
		t.Errorf("pending = %+v, error = %v, want nothing pending", after, err)
	}
	if _, isKept := k.keys.getPendingRestore(); isKept {
		t.Error("the key store keeps the secret of the words after the join")
	}
}

func TestCompleteRestore_EndsTheJoinWithTheChainTheRestoreItselfWrote(t *testing.T) {
	t.Parallel()
	k := newRestoreKit(t, "Phone")
	if err := k.start.Execute(t.Context(), getLegalWords(), "", true); err != nil {
		t.Fatal(err)
	}
	uploaded := k.getChain(t)

	if err := k.complete.Execute(t.Context(), syncPlugin, uploaded); err != nil {
		t.Fatalf("error = %v, want the join done: the server holds the chain of this device", err)
	}

	if !bytes.Equal(k.getChain(t), uploaded) {
		t.Error("the join changed the chain of this device, want it as the server holds it")
	}
	if after, err := k.pending.Execute(t.Context()); err != nil || after.IsPending {
		t.Errorf("pending = %+v, error = %v, want nothing pending", after, err)
	}
	if _, isKept := k.keys.getPendingRestore(); isKept {
		t.Error("the key store keeps the secret of the words after the join")
	}
}

func TestCompleteRestore_AdoptsAChainThatExtendsTheOneTheRestoreWrote(t *testing.T) {
	t.Parallel()
	phone, desktop := newRestoreKit(t, "Phone"), newRestoreKit(t, "Desktop")
	for _, k := range []restoreKit{phone, desktop} {
		if err := k.start.Execute(t.Context(), getLegalWords(), "", true); err != nil {
			t.Fatal(err)
		}
	}
	if err := desktop.complete.Execute(t.Context(), syncPlugin, phone.getChain(t)); err != nil {
		t.Fatal(err)
	}
	extended := desktop.getChain(t)

	if err := phone.complete.Execute(t.Context(), syncPlugin, extended); err != nil {
		t.Fatalf("error = %v, want the join done: the chain lists this device", err)
	}

	if !bytes.Equal(phone.getChain(t), extended) {
		t.Error("the chain of the phone is not the chain of the server")
	}
	sealed, err := desktop.seal.Execute(t.Context(), syncPlugin, []byte(sealContext), []byte("catalog"))
	if err != nil {
		t.Fatal(err)
	}
	if opened, err := phone.open.Execute(t.Context(), syncPlugin, []byte(sealContext), sealed); err != nil || string(opened) != "catalog" {
		t.Errorf("opened = %q, error = %v, want the text of the other device: the join takes the new keys", opened, err)
	}
	if _, isKept := phone.keys.getPendingRestore(); isKept {
		t.Error("the key store keeps the secret of the words after the join")
	}
}

func TestCompleteRestore_NeedsThePluginID(t *testing.T) {
	t.Parallel()
	k := newRestoreKit(t, "Phone")
	if err := k.start.Execute(t.Context(), getLegalWords(), "", true); err != nil {
		t.Fatal(err)
	}

	if err := k.complete.Execute(t.Context(), "", nil); err == nil {
		t.Error("the restore completed with no plugin id")
	}
}

func TestCompleteRestore_RefusesWhenNothingIsPending(t *testing.T) {
	t.Parallel()
	first := newRestoreKit(t, "Desktop")
	if _, err := first.create.Execute(t.Context(), getLegalWords()); err != nil {
		t.Fatal(err)
	}
	k := newRestoreKit(t, "Phone")

	err := k.complete.Execute(t.Context(), syncPlugin, first.getChain(t))

	if !errors.Is(err, identitydomain.ErrNoPendingRestore) || len(k.keys.snapshot()) != 0 {
		t.Errorf("error = %v with %v in the key store, want ErrNoPendingRestore and nothing written", err, k.keys.snapshot())
	}
}

func TestCompleteRestore_RefusesAChainOfAnotherRootAndChangesNothing(t *testing.T) {
	t.Parallel()
	stranger := newRestoreKit(t, "Stranger")
	if _, err := stranger.create.Execute(t.Context(), getOtherWords()); err != nil {
		t.Fatal(err)
	}
	k := newRestoreKit(t, "Phone")
	if err := k.start.Execute(t.Context(), getLegalWords(), "", true); err != nil {
		t.Fatal(err)
	}
	before := k.keys.snapshot()

	err := k.complete.Execute(t.Context(), syncPlugin, stranger.getChain(t))

	if !errors.Is(err, identitydomain.ErrInvalidChain) || !maps.Equal(k.keys.snapshot(), before) {
		t.Errorf("error = %v, want ErrInvalidChain and the restored identity as it was", err)
	}
	if pending, err := k.pending.Execute(t.Context()); err != nil || !pending.IsPending {
		t.Errorf("pending = %+v, error = %v, want the join still pending", pending, err)
	}
}

func TestCompleteRestore_RefusesABrokenChainAndChangesNothing(t *testing.T) {
	t.Parallel()
	first := newRestoreKit(t, "Desktop")
	if _, err := first.create.Execute(t.Context(), getLegalWords()); err != nil {
		t.Fatal(err)
	}
	valid := first.getChain(t)
	changed := bytes.Clone(valid)
	changed[len(changed)/2] ^= 1

	for name, chain := range map[string][]byte{
		"bytes that are no chain": []byte("not a chain"),
		"a cut chain":             valid[:len(valid)-1],
		"a changed byte":          changed,
	} {
		k := newRestoreKit(t, "Phone")
		if err := k.start.Execute(t.Context(), getLegalWords(), "", true); err != nil {
			t.Fatal(err)
		}
		before := k.keys.snapshot()

		err := k.complete.Execute(t.Context(), syncPlugin, chain)

		if !errors.Is(err, identitydomain.ErrInvalidChain) || !maps.Equal(k.keys.snapshot(), before) {
			t.Errorf("%s: error = %v, want ErrInvalidChain and the restored identity as it was", name, err)
		}
	}
}

func TestCompleteRestore_ReportsAKeyStoreThatRefusesAndKeepsTheJoinPending(t *testing.T) {
	t.Parallel()
	first := newRestoreKit(t, "Desktop")
	if _, err := first.create.Execute(t.Context(), getLegalWords()); err != nil {
		t.Fatal(err)
	}
	k := newRestoreKit(t, "Phone")
	if err := k.start.Execute(t.Context(), getLegalWords(), "", true); err != nil {
		t.Fatal(err)
	}
	before := k.keys.snapshot()
	k.keys.failSets(errBroken)

	err := k.complete.Execute(t.Context(), syncPlugin, first.getChain(t))

	if !errors.Is(err, identitydomain.ErrKeyStore) || !errors.Is(err, errBroken) || !maps.Equal(k.keys.snapshot(), before) {
		t.Errorf("error = %v, want ErrKeyStore wrapping the failure and the restored identity as it was", err)
	}
	if pending, err := k.pending.Execute(t.Context()); err != nil || !pending.IsPending {
		t.Errorf("pending = %+v, error = %v, want the join still pending", pending, err)
	}
}

func TestCompleteRestore_ClearsTheJoinAfterTheIdentityWasDeleted(t *testing.T) {
	t.Parallel()
	k := newRestoreKit(t, "Phone")
	if err := k.start.Execute(t.Context(), getLegalWords(), "", true); err != nil {
		t.Fatal(err)
	}
	if err := k.keys.DeleteKey(t.Context(), keyName); err != nil {
		t.Fatal(err)
	}

	err := k.complete.Execute(t.Context(), syncPlugin, nil)

	if !errors.Is(err, identitydomain.ErrNoPendingRestore) {
		t.Errorf("error = %v, want ErrNoPendingRestore", err)
	}
	if _, isKept := k.keys.getPendingRestore(); isKept {
		t.Error("the key store keeps a join that can no longer be done")
	}
	if len(k.keys.snapshot()) != 0 {
		t.Errorf("the key store holds %v, want nothing written", k.keys.snapshot())
	}
}

func TestCompleteRestore_KeepsTheRestoreThatReplacedTheOneItRead(t *testing.T) {
	t.Parallel()
	k := newRestoreKit(t, "Phone")
	if err := k.start.Execute(t.Context(), getLegalWords(), "", true); err != nil {
		t.Fatal(err)
	}
	completeFirst := k.complete.PrepareExecute(t.Context(), nil)
	if err := identity.NewDeleteIdentity(k.deps).Execute(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := k.start.Execute(t.Context(), getOtherWords(), "", true); err != nil {
		t.Fatal(err)
	}

	err := completeFirst()

	if !errors.Is(err, identitydomain.ErrNoPendingRestore) {
		t.Errorf("error = %v, want ErrNoPendingRestore", err)
	}
	pending, err := k.pending.Execute(t.Context())
	if err != nil || !pending.IsPending || !bytes.Equal(pending.RootSignKey, k.getRootSignKey(t, getOtherWords())) {
		t.Errorf("pending = %+v, %v, want the second restore still pending", pending, err)
	}
}

func TestCompleteRestore_ClearsThePendingRestoreSoThatSigningIsRefusedAgain(t *testing.T) {
	t.Parallel()
	k := newRestoreKit(t, "Phone")
	if err := k.start.Execute(t.Context(), getLegalWords(), "", true); err != nil {
		t.Fatal(err)
	}
	if err := k.complete.Execute(t.Context(), syncPlugin, nil); err != nil {
		t.Fatal(err)
	}

	if _, err := k.sign.Execute(t.Context(), syncPlugin, []byte("message")); !errors.Is(err, identitydomain.ErrNoPendingRestore) {
		t.Errorf("SignAsRecovery() error = %v, want ErrNoPendingRestore", err)
	}
	if err := k.complete.Execute(t.Context(), syncPlugin, nil); !errors.Is(err, identitydomain.ErrNoPendingRestore) {
		t.Errorf("a second CompleteRestore() error = %v, want ErrNoPendingRestore", err)
	}
}

func (k restoreKit) kitOf(tb testing.TB, words []string) identitydomain.Kit {
	tb.Helper()
	if isSaved, err := k.saveKit.Execute(tb.Context(), words, nil); err != nil || !isSaved {
		tb.Fatalf("save recovery kit: %v, %v", isSaved, err)
	}
	made, ok := k.saver.getLast()
	if !ok {
		tb.Fatal("no kit reached the saver")
	}
	return made
}

func TestStartRestore_ConcurrentCreateResultsInOneIdentity(t *testing.T) {
	t.Parallel()
	k := newRestoreKit(t, "Phone")
	other := identity.NewSeededCreate(k.deps)
	var arrived atomic.Int32
	both := make(chan struct{})
	var once sync.Once
	k.keys.onGet = func() {
		if arrived.Add(1) >= 2 {
			once.Do(func() { close(both) })
		}
		select {
		case <-both:
		case <-time.After(300 * time.Millisecond):
		}
	}
	errs := make([]error, 2)
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		errs[0] = k.start.Execute(t.Context(), getLegalWords(), "", true)
	}()
	go func() {
		defer wg.Done()
		_, errs[1] = other.Execute(t.Context(), getOtherWords())
	}()
	wg.Wait()
	k.keys.onGet = nil

	succeeded, refused := 0, 0
	for _, err := range errs {
		switch {
		case err == nil:
			succeeded++
		case errors.Is(err, identitydomain.ErrIdentityExists):
			refused++
		}
	}
	if succeeded != 1 || refused != 1 {
		t.Errorf("succeeded = %d, refused = %d, want 1 and 1", succeeded, refused)
	}
	if _, err := k.get.Execute(t.Context()); err != nil {
		t.Errorf("GetIdentity() error = %v, want the one identity", err)
	}
}

func TestStartRestore_NoTimerJoinsOrDropsThePendingJoin(t *testing.T) {
	t.Parallel()
	k := newRestoreKit(t, "Phone")
	if err := k.start.Execute(t.Context(), getLegalWords(), "", true); err != nil {
		t.Fatal(err)
	}
	before := k.keys.snapshot()

	k.clock.Advance(72 * time.Hour)

	if pending, err := k.pending.Execute(t.Context()); err != nil || !pending.IsPending {
		t.Errorf("pending = %+v, error = %v, want the join still pending", pending, err)
	}
	if !maps.Equal(k.keys.snapshot(), before) {
		t.Error("the restored identity changed with no join")
	}
	if _, err := k.get.Execute(t.Context()); err != nil {
		t.Errorf("GetIdentity() error = %v, want the restored identity", err)
	}
}

func TestStartRestore_RefusesWhenTheKeyStoreCannotKeepTheRestore(t *testing.T) {
	t.Parallel()
	k := newRestoreKit(t, "Phone")
	k.keys.failSets(errBroken)

	err := k.start.Execute(t.Context(), getLegalWords(), "", true)

	if !errors.Is(err, identitydomain.ErrKeyStore) || !errors.Is(err, errBroken) {
		t.Errorf("error = %v, want ErrKeyStore wrapping the failure", err)
	}
	if _, err := k.get.Execute(t.Context()); !errors.Is(err, identitydomain.ErrNoIdentity) {
		t.Errorf("GetIdentity() error = %v, want ErrNoIdentity", err)
	}
	if pending, perr := k.pending.Execute(t.Context()); perr != nil || pending.IsPending {
		t.Errorf("pending = %+v, error = %v, want nothing pending", pending, perr)
	}
}

func TestGetPendingRestore_ReadsTheRestoreBackAfterTheAppStartedAgain(t *testing.T) {
	t.Parallel()
	k := newRestoreKit(t, "Phone")
	if err := k.start.Execute(t.Context(), getLegalWords(), "", true); err != nil {
		t.Fatal(err)
	}
	before, err := k.pending.Execute(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	expected, err := newKit("Desktop").create.Execute(t.Context(), getLegalWords())
	if err != nil {
		t.Fatal(err)
	}
	restarted := identity.NewDeps(k.keys, fakeNames{name: "Phone"}, k.clock, testsupport.GetMachineEntropy()).WithChains(k.chains)

	after, err := identity.NewGetPendingRestore(restarted).Execute(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !after.IsPending || !bytes.Equal(after.RootSignKey, before.RootSignKey) || !bytes.Equal(after.DeviceSignKey, before.DeviceSignKey) {
		t.Fatalf("pending = %+v, want the root key and the device key the restore had before the restart (%+v)", after, before)
	}
	if err := identity.NewCompleteRestore(restarted).Execute(t.Context(), syncPlugin, nil); err != nil {
		t.Fatal(err)
	}

	got, err := identity.NewGetIdentity(restarted).Execute(t.Context())
	if err != nil || got.AccountFingerprint != expected.AccountFingerprint {
		t.Errorf("identity = %+v, error = %v, want the account of the words", got, err)
	}
	if _, isKept := k.keys.getPendingRestore(); isKept {
		t.Error("the key store keeps the restore after it completed")
	}
}

func TestCompleteRestore_KeepsTheRestoredIdentityAndItsJoinAfterAnOutdatedAnswer(t *testing.T) {
	t.Parallel()
	_, _, made := kitOfRestoredPhone(t)
	k := newRestoreKit(t, "Tablet")
	if err := k.start.Execute(t.Context(), getLegalWords(), made.ChainMark, false); err != nil {
		t.Fatal(err)
	}
	before := k.keys.snapshot()

	err := k.complete.Execute(t.Context(), syncPlugin, nil)

	if !errors.Is(err, identitydomain.ErrChainOutdated) {
		t.Fatalf("error = %v, want ErrChainOutdated", err)
	}
	if _, isKept := k.keys.getPendingRestore(); !isKept {
		t.Error("the key store dropped the join after the refusal")
	}
	if !maps.Equal(k.keys.snapshot(), before) {
		t.Error("the restored identity changed after the refusal")
	}
	if _, err := k.get.Execute(t.Context()); err != nil {
		t.Errorf("GetIdentity() error = %v, want the restored identity", err)
	}
}

func TestDeleteIdentity_DropsThePendingRestoreAndItsSecret(t *testing.T) {
	t.Parallel()
	k := newRestoreKit(t, "Phone")
	if err := k.start.Execute(t.Context(), getLegalWords(), "", true); err != nil {
		t.Fatal(err)
	}

	if err := identity.NewDeleteIdentity(k.deps).Execute(t.Context()); err != nil {
		t.Fatal(err)
	}

	if pending, err := k.pending.Execute(t.Context()); err != nil || pending.IsPending {
		t.Errorf("pending = %+v, error = %v, want nothing pending", pending, err)
	}
	if _, isKept := k.keys.getPendingRestore(); isKept {
		t.Error("the key store keeps the secret of the words")
	}
}
