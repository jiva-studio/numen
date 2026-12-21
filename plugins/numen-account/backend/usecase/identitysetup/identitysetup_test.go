package identitysetup_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-account/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/usecase/identitysetup"
)

type fakeCreator struct {
	identity session.Identity
	err      error
	calls    int
	reads    int
}

func (c *fakeCreator) GetPublicIdentity(context.Context) (session.Identity, error) {
	c.reads++
	if c.calls == 0 && c.err == nil {
		return session.Identity{}, session.ErrNoIdentity
	}
	return c.identity, c.err
}

func (c *fakeCreator) GetOrCreateIdentity(context.Context) (session.Identity, error) {
	c.calls++
	return c.identity, c.err
}

func TestGetOrCreate_ReportsWhetherTheBackupIsMade(t *testing.T) {
	for _, isBackedUp := range []bool{false, true} {
		creator := &fakeCreator{identity: session.Identity{AccountFingerprint: "acct", IsBackedUp: isBackedUp}}

		got, err := identitysetup.NewGetOrCreate(creator).Execute(t.Context())

		if err != nil || got != isBackedUp || creator.calls != 1 {
			t.Errorf("Execute() = %v, %v after %d calls, want %v", got, err, creator.calls, isBackedUp)
		}
	}
}

func TestGetOrCreate_FailsWithErrKeyStoreWhenTheKeyStoreRefuses(t *testing.T) {
	creator := &fakeCreator{err: session.ErrKeyStore}

	if _, err := identitysetup.NewGetOrCreate(creator).Execute(t.Context()); !errors.Is(err, session.ErrKeyStore) {
		t.Errorf("error = %v, want ErrKeyStore", err)
	}
}

func TestIsBackedUp_ReadsTheIdentityWithoutCreatingOne(t *testing.T) {
	creator := &fakeCreator{identity: session.Identity{AccountFingerprint: "acct", IsBackedUp: true}}
	setup := identitysetup.NewGetOrCreate(creator)

	before, err := setup.IsBackedUp(t.Context())
	if err != nil || before || creator.calls != 0 {
		t.Fatalf("IsBackedUp() on a device with no identity = %v, %v after %d creations, want false and no creation", before, err, creator.calls)
	}
	if _, err := setup.Execute(t.Context()); err != nil {
		t.Fatal(err)
	}
	after, err := setup.IsBackedUp(t.Context())

	if err != nil || !after || creator.calls != 1 || creator.reads != 2 {
		t.Errorf("IsBackedUp() = %v, %v after %d creations and %d reads, want true, 1 and 2", after, err, creator.calls, creator.reads)
	}
}

func TestIsBackedUp_FailsWithErrKeyStoreWhenTheKeyStoreRefuses(t *testing.T) {
	creator := &fakeCreator{err: session.ErrKeyStore}

	if _, err := identitysetup.NewGetOrCreate(creator).IsBackedUp(t.Context()); !errors.Is(err, session.ErrKeyStore) {
		t.Errorf("error = %v, want ErrKeyStore", err)
	}
}

func TestGetOrCreate_ReportsNoBackupWhenTheKeyStoreRejects(t *testing.T) {
	creator := &fakeCreator{identity: session.Identity{IsBackedUp: true}, err: session.ErrKeyStore}
	setup := identitysetup.NewGetOrCreate(creator)

	created, createErr := setup.Execute(t.Context())
	read, readErr := setup.IsBackedUp(t.Context())

	if created || read || createErr == nil || readErr == nil {
		t.Errorf("Execute = %v, %v and IsBackedUp = %v, %v; want no backup with the error", created, createErr, read, readErr)
	}
}

func TestIsBackedUp_ReportsNoBackupForAnIdentityNotBackedUp(t *testing.T) {
	creator := &fakeCreator{identity: session.Identity{AccountFingerprint: "acct", IsBackedUp: false}, calls: 1}

	if got, err := identitysetup.NewGetOrCreate(creator).IsBackedUp(t.Context()); err != nil || got {
		t.Errorf("IsBackedUp() = %v, %v; want false", got, err)
	}
}
