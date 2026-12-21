package identitywire_test

import (
	"context"
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/api"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/identitysetup"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/wire/identitywire"
)

type countedCreator struct {
	creations int
}

func (c *countedCreator) GetPublicIdentity(context.Context) (session.Identity, error) {
	if c.creations == 0 {
		return session.Identity{}, session.ErrNoIdentity
	}
	return session.Identity{AccountFingerprint: "acct", IsBackedUp: false}, nil
}

func (c *countedCreator) GetOrCreateIdentity(context.Context) (session.Identity, error) {
	c.creations++
	return session.Identity{AccountFingerprint: "acct", IsBackedUp: false}, nil
}

func TestGetOrCreateIdentity_CreatesNothingForARequestThatIsReadOnly(t *testing.T) {
	creator := &countedCreator{}
	identity := identitywire.New(identitysetup.NewGetOrCreate(creator))

	read, err := identity.GetOrCreateIdentity(t.Context(), api.GetOrCreateIdentityRequest{IsReadOnly: true})
	if err != nil || read.IsBackedUp || creator.creations != 0 {
		t.Fatalf("read only = %+v, %v after %d creations, want no backup and no creation", read, err, creator.creations)
	}
	if _, err := identity.GetOrCreateIdentity(t.Context(), api.GetOrCreateIdentityRequest{IsReadOnly: false}); err != nil || creator.creations != 1 {
		t.Errorf("error = %v after %d creations, want one creation", err, creator.creations)
	}
}
