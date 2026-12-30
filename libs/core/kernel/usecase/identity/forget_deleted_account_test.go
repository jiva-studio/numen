package identity_test

import (
	"errors"
	"maps"
	"testing"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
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
