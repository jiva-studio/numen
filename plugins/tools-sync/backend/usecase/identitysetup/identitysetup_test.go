package identitysetup_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/identitysetup"
)

type fakeCreator struct {
	identity session.Identity
	err      error
	calls    int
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
