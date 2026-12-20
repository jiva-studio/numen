package account_test

import (
	"bytes"
	"crypto/ed25519"
	"errors"
	"testing"

	sdk "github.com/jiva-studio/numen/libs/plugin/sdk-go/account"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/account/accounttest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/internal/adapter/account"
)

const pluginID = "md.numen.connections.compute"

var errHostDown = errors.New("the host stopped answering")

func newAccount(t *testing.T) (*account.Account, *accounttest.Fake) {
	t.Helper()
	host := accounttest.NewFake(t, pluginID)
	endpoint, err := hostcall.ReadVars(host.BuildVars("plugin-token"))
	if err != nil {
		t.Fatal(err)
	}
	return account.New(sdk.NewClient(endpoint)), host
}

func TestGetPublicIdentity_ReturnsTheAccountKeyAndChainOfTheDevice(t *testing.T) {
	adapter, host := newAccount(t)

	got, err := adapter.GetPublicIdentity(t.Context())

	want := host.Public()
	if err != nil {
		t.Fatal(err)
	}
	if got.AccountFingerprint != want.AccountFingerprint || !bytes.Equal(got.DeviceSignKey, want.DeviceSignKey) || !bytes.Equal(got.Chain, want.Chain) {
		t.Errorf("identity = %+v, want %+v", got, want)
	}
}

func TestGetPublicIdentity_ReturnsErrNoIdentityWhereTheDeviceHasNone(t *testing.T) {
	adapter, host := newAccount(t)
	host.RemoveIdentity()

	got, err := adapter.GetPublicIdentity(t.Context())

	if !errors.Is(err, session.ErrNoIdentity) || got.AccountFingerprint != "" {
		t.Errorf("identity = %+v, error = %v, want none and session.ErrNoIdentity", got, err)
	}
}

func TestGetPublicIdentity_ReturnsTheFailureOfTheHostAsNoMissingIdentity(t *testing.T) {
	adapter, host := newAccount(t)
	host.Fail(errHostDown)

	_, err := adapter.GetPublicIdentity(t.Context())

	if err == nil || errors.Is(err, session.ErrNoIdentity) {
		t.Errorf("error = %v, want a failure that is not session.ErrNoIdentity", err)
	}
}

func TestGetOrCreateIdentity_CreatesAnIdentityWhereTheDeviceHasNone(t *testing.T) {
	adapter, host := newAccount(t)
	host.RemoveIdentity()

	got, err := adapter.GetOrCreateIdentity(t.Context())

	if err != nil {
		t.Fatal(err)
	}
	if want := host.Public(); want.AccountFingerprint == "" || got.AccountFingerprint != want.AccountFingerprint || !bytes.Equal(got.Chain, want.Chain) {
		t.Errorf("identity = %+v, want the one the host created, %+v", got, want)
	}
}

func TestGetOrCreateIdentity_ReturnsTheFailureOfTheHost(t *testing.T) {
	adapter, host := newAccount(t)
	host.Fail(errHostDown)

	got, err := adapter.GetOrCreateIdentity(t.Context())

	if err == nil || errors.Is(err, session.ErrNoIdentity) || got.AccountFingerprint != "" {
		t.Errorf("identity = %+v, error = %v, want none and a failure that is not session.ErrNoIdentity", got, err)
	}
}

func TestSignAsDevice_SignsWithTheKeyOfTheDeviceForThisPlugin(t *testing.T) {
	adapter, host := newAccount(t)
	message := []byte("challenge of the sign-in server")

	signature, err := adapter.SignAsDevice(t.Context(), message)

	if err != nil {
		t.Fatal(err)
	}
	if len(signature) != ed25519.SignatureSize || !identity.VerifyForPlugin(host.Public().DeviceSignKey, pluginID, message, [ed25519.SignatureSize]byte(signature)) {
		t.Errorf("signature %x does not verify with the key of the device for %s", signature, pluginID)
	}
}

func TestSignAsDevice_ReturnsErrNoIdentityWhereTheDeviceHasNone(t *testing.T) {
	adapter, host := newAccount(t)
	host.RemoveIdentity()

	_, err := adapter.SignAsDevice(t.Context(), []byte("challenge of the sign-in server"))

	if !errors.Is(err, session.ErrNoIdentity) || !errors.Is(err, sdk.ErrNoIdentity) {
		t.Errorf("error = %v, want session.ErrNoIdentity joined with the error of the host", err)
	}
}

func TestSignAsDevice_ReturnsTheFailureOfTheHost(t *testing.T) {
	adapter, host := newAccount(t)
	host.Fail(errHostDown)

	_, err := adapter.SignAsDevice(t.Context(), []byte("challenge of the sign-in server"))

	if err == nil || errors.Is(err, session.ErrNoIdentity) {
		t.Errorf("error = %v, want a failure that is not session.ErrNoIdentity", err)
	}
}
