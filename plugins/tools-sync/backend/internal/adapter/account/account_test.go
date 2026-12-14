package account_test

import (
	"errors"
	"testing"

	sdk "github.com/jiva-studio/numen/libs/plugin/sdk-go/account"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/account/accounttest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/account"
)

func newAccount(t *testing.T, fake *accounttest.Fake) *account.Account {
	t.Helper()
	endpoint, err := hostcall.ReadVars(fake.BuildVars("token"))
	if err != nil {
		t.Fatal(err)
	}
	return account.New(sdk.NewClient(endpoint))
}

func TestAHostWhoseKeyStoreFailsGivesErrKeyStoreToTheSignIn(t *testing.T) {
	fake := accounttest.NewFake(t, syncprotocol.SignInPluginID)
	fake.FailKeyStore(true)
	identity := newAccount(t, fake)

	_, readErr := identity.GetPublicIdentity(t.Context())
	_, signErr := identity.SignAsDevice(t.Context(), []byte("challenge"))

	for name, err := range map[string]error{"read": readErr, "sign": signErr} {
		if !errors.Is(err, session.ErrKeyStore) || errors.Is(err, session.ErrNoIdentity) {
			t.Errorf("%s: error = %v, want session.ErrKeyStore", name, err)
		}
	}
}

func TestAHostWithoutAnIdentityGivesErrNoIdentityToTheSignIn(t *testing.T) {
	fake := accounttest.NewFake(t, syncprotocol.SignInPluginID)
	fake.RemoveIdentity()

	_, err := newAccount(t, fake).GetPublicIdentity(t.Context())

	if !errors.Is(err, session.ErrNoIdentity) || errors.Is(err, session.ErrKeyStore) {
		t.Errorf("error = %v, want session.ErrNoIdentity", err)
	}
}
