package identity_test

import (
	"bytes"
	"errors"
	"maps"
	"testing"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/identity"
)

func (k restoreKit) removeAndRestore(tb testing.TB) {
	tb.Helper()
	if err := identity.NewDeleteIdentity(k.deps).Execute(tb.Context()); err != nil {
		tb.Fatal(err)
	}
	if err := k.start.Execute(tb.Context(), getLegalWords(), "", true); err != nil {
		tb.Fatal(err)
	}
}

func newJoinedTablet(t *testing.T) (tablet restoreKit, reopened []byte) {
	t.Helper()
	_, current, _ := kitOfRestoredPhone(t)
	tablet = newRestoreKit(t, "Tablet")
	if err := tablet.start.Execute(t.Context(), getLegalWords(), "", true); err != nil {
		t.Fatal(err)
	}
	if err := tablet.complete.Execute(t.Context(), syncPlugin, current); err != nil {
		t.Fatal(err)
	}
	// Another device opened a new account of the same words.
	laptop := newRestoreKit(t, "Laptop")
	if err := laptop.start.Execute(t.Context(), getLegalWords(), "", true); err != nil {
		t.Fatal(err)
	}
	return tablet, laptop.getChain(t)
}

func TestForgetDeletedAccount_LetsARestoreJoinTheShorterChainOfTheNewAccount(t *testing.T) {
	t.Parallel()
	for name, hasNewAccount := range map[string]bool{"another device opened the account again": true, "the server holds no account": false} {
		tablet, chain := newJoinedTablet(t)
		if !hasNewAccount {
			chain = nil
		}
		public, err := tablet.public.Execute(t.Context())
		if err != nil {
			t.Fatal(err)
		}

		if err := identity.NewForgetDeletedAccount(tablet.deps).Execute(t.Context(), public.AccountFingerprint); err != nil {
			t.Fatal(err)
		}
		tablet.removeAndRestore(t)

		if err := tablet.complete.Execute(t.Context(), syncPlugin, chain); err != nil {
			t.Errorf("%s: CompleteRestore = %v, want the join done", name, err)
		}
		if pending, err := tablet.pending.Execute(t.Context()); err != nil || pending.IsPending {
			t.Errorf("%s: pending = %+v, %v; want no join left", name, pending, err)
		}
	}
}

func TestForgetDeletedAccount_ChangesNothingForAnotherAccount(t *testing.T) {
	t.Parallel()
	tablet, chain := newJoinedTablet(t)
	before := tablet.keys.snapshot()

	if err := identity.NewForgetDeletedAccount(tablet.deps).Execute(t.Context(), "0000 0000 0000 0000"); err != nil {
		t.Fatal(err)
	}

	if !maps.Equal(tablet.keys.snapshot(), before) {
		t.Error("the deletion of another account changed what this device keeps")
	}
	tablet.removeAndRestore(t)
	for name, answer := range map[string][]byte{"a shorter chain": chain, "no chain": nil} {
		if err := tablet.complete.Execute(t.Context(), syncPlugin, answer); !errors.Is(err, identitydomain.ErrChainOutdated) {
			t.Errorf("CompleteRestore with %s = %v, want ErrChainOutdated", name, err)
		}
	}
}

func TestForgetDeletedAccount_KeepsTheIdentityAndRepeatsWithoutAnError(t *testing.T) {
	t.Parallel()
	tablet, _ := newJoinedTablet(t)
	before, err := tablet.public.Execute(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	forget := identity.NewForgetDeletedAccount(tablet.deps)

	for range 2 {
		if err := forget.Execute(t.Context(), before.AccountFingerprint); err != nil {
			t.Fatal(err)
		}
	}

	if after, err := tablet.public.Execute(t.Context()); err != nil || after.DeviceFingerprint != before.DeviceFingerprint || after.ChainLength != before.ChainLength {
		t.Errorf("identity = %+v, %v; want the identity of the device unchanged", after, err)
	}
}

func TestForgetDeletedAccount_RefusesADeviceWithNoIdentity(t *testing.T) {
	t.Parallel()
	k := newRestoreKit(t, "Tablet")

	if err := identity.NewForgetDeletedAccount(k.deps).Execute(t.Context(), "0000"); !errors.Is(err, identitydomain.ErrNoIdentity) {
		t.Errorf("Execute = %v, want ErrNoIdentity", err)
	}
}

func newTabletRestoredFromKit(t *testing.T) (tablet restoreKit, fingerprint string) {
	t.Helper()
	_, _, made := kitOfRestoredPhone(t)
	tablet = newRestoreKit(t, "Tablet")
	if err := tablet.startKit.Execute(t.Context(), pick(t, made, 1, 2), made.ChainMark, false); err != nil {
		t.Fatal(err)
	}
	return tablet, made.AccountFingerprint
}

func TestForgetDeletedAccount_LetsARestoreFromTheKitCompleteWithoutAChain(t *testing.T) {
	t.Parallel()
	tablet, fingerprint := newTabletRestoredFromKit(t)

	if err := identity.NewForgetDeletedAccount(tablet.deps).Execute(t.Context(), fingerprint); err != nil {
		t.Fatal(err)
	}

	if pending, err := tablet.pending.Execute(t.Context()); err != nil || !pending.IsPending {
		t.Fatalf("pending = %+v, %v; want the join still pending after the deletion", pending, err)
	}
	if err := tablet.complete.Execute(t.Context(), syncPlugin, nil); err != nil {
		t.Errorf("CompleteRestore = %v, want the join done", err)
	}
	if got, err := tablet.get.Execute(t.Context()); err != nil || got.AccountFingerprint != fingerprint {
		t.Errorf("identity = %+v, %v; want the account of the kit", got, err)
	}
}

func TestForgetDeletedAccount_LetsTheDeviceThatDeletedTheAccountRestoreFromTheKit(t *testing.T) {
	t.Parallel()
	tablet, _ := newJoinedTablet(t)
	made := tablet.kitOf(t, getLegalWords())
	forget := identity.NewForgetDeletedAccount(tablet.deps)
	if err := forget.Execute(t.Context(), made.AccountFingerprint); err != nil {
		t.Fatal(err)
	}
	if err := identity.NewDeleteIdentity(tablet.deps).Execute(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := tablet.startKit.Execute(t.Context(), pick(t, made, 2, 3), made.ChainMark, false); err != nil {
		t.Fatal(err)
	}

	if err := forget.Execute(t.Context(), made.AccountFingerprint); err != nil {
		t.Fatal(err)
	}

	if err := tablet.complete.Execute(t.Context(), syncPlugin, nil); err != nil {
		t.Errorf("CompleteRestore = %v, want the join done", err)
	}
}

func TestForgetDeletedAccount_KeepsTheMarkForgottenAfterTheAppStartedAgain(t *testing.T) {
	t.Parallel()
	tablet, fingerprint := newTabletRestoredFromKit(t)
	before, err := tablet.pending.Execute(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := identity.NewForgetDeletedAccount(tablet.deps).Execute(t.Context(), fingerprint); err != nil {
		t.Fatal(err)
	}
	restarted := identity.NewDeps(tablet.keys, fakeNames{name: "Tablet"}, tablet.clock, testsupport.GetMachineEntropy()).WithChains(tablet.chains)

	after, err := identity.NewGetPendingRestore(restarted).Execute(t.Context())

	if err != nil || !after.IsPending || !bytes.Equal(after.RootSignKey, before.RootSignKey) || !bytes.Equal(after.DeviceSignKey, before.DeviceSignKey) {
		t.Fatalf("pending = %+v, %v; want the restore of before the restart (%+v)", after, err, before)
	}
	if err := identity.NewCompleteRestore(restarted).Execute(t.Context(), syncPlugin, nil); err != nil {
		t.Errorf("CompleteRestore = %v, want the join done", err)
	}
}

func TestForgetDeletedAccount_LetsAJoinThatAlreadyReadTheRestoreComplete(t *testing.T) {
	t.Parallel()
	tablet, fingerprint := newTabletRestoredFromKit(t)
	complete := tablet.complete.PrepareExecute(t.Context(), nil)

	if err := identity.NewForgetDeletedAccount(tablet.deps).Execute(t.Context(), fingerprint); err != nil {
		t.Fatal(err)
	}

	if err := complete(); err != nil {
		t.Errorf("CompleteRestore = %v, want the join done", err)
	}
}

func TestForgetDeletedAccount_KeepsTheMarkForTheDeletionOfAnotherAccount(t *testing.T) {
	t.Parallel()
	older, _, made := kitOfRestoredPhone(t)
	tablet := newRestoreKit(t, "Tablet")
	if err := tablet.start.Execute(t.Context(), getLegalWords(), made.ChainMark, false); err != nil {
		t.Fatal(err)
	}
	before, _ := tablet.keys.getPendingRestore()

	if err := identity.NewForgetDeletedAccount(tablet.deps).Execute(t.Context(), accountOfWords(t, getOtherWords())); err != nil {
		t.Fatal(err)
	}

	if after, _ := tablet.keys.getPendingRestore(); after != before {
		t.Error("the deletion of another account changed the pending restore")
	}
	for name, answer := range map[string][]byte{"a chain without the mark": older, "no chain": nil} {
		if err := tablet.complete.Execute(t.Context(), syncPlugin, answer); !errors.Is(err, identitydomain.ErrChainOutdated) {
			t.Errorf("CompleteRestore with %s = %v, want ErrChainOutdated", name, err)
		}
	}
}

func TestForgetDeletedAccount_KeepsTheMarkWhenTheKeyStoreRefuses(t *testing.T) {
	t.Parallel()
	tablet, fingerprint := newTabletRestoredFromKit(t)
	forget := identity.NewForgetDeletedAccount(tablet.deps)
	tablet.keys.failSets(errBroken)

	if err := forget.Execute(t.Context(), fingerprint); !errors.Is(err, identitydomain.ErrKeyStore) || !errors.Is(err, errBroken) {
		t.Errorf("Execute = %v, want ErrKeyStore wrapping the failure", err)
	}
	tablet.keys.failSets(nil)
	if err := tablet.complete.Execute(t.Context(), syncPlugin, nil); !errors.Is(err, identitydomain.ErrChainOutdated) {
		t.Errorf("CompleteRestore = %v, want ErrChainOutdated while the mark is kept", err)
	}

	if err := forget.Execute(t.Context(), fingerprint); err != nil {
		t.Fatal(err)
	}
	if err := tablet.complete.Execute(t.Context(), syncPlugin, nil); err != nil {
		t.Errorf("CompleteRestore = %v, want the join done after the deletion was put again", err)
	}
}
