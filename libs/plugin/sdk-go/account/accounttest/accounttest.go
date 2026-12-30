// Package accounttest is a host that serves the identity of a device, for the tests of a plugin that signs in
// with it. The identity is a real record of libs/shared/identity made in memory, so a signature it makes
// verifies with identity.VerifyForPlugin.
package accounttest

import (
	"context"
	"crypto/rand"
	"net/http/httptest"
	"net/url"
	"slices"
	"sync"
	"testing"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/account"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

// Fake serves the account service of a host on a loopback port for as long as the test runs. It signs
// under the plugin id it was made for, whatever the token of the call is.
type Fake struct {
	t        *testing.T
	port     string
	pluginID string

	mu                sync.Mutex
	state             *identity.State
	failure           error
	isKeyStoreFailing bool
	created           int
	deleted           []string
}

// NewFake starts a host with an identity, serving a plugin of the id, and stops it when the test ends.
func NewFake(t *testing.T, pluginID string) *Fake {
	t.Helper()
	fake := &Fake{t: t, pluginID: pluginID}
	fake.CreateIdentity()
	_, handler := numenv1connect.NewHostAccountServiceHandler(&service{fake: fake})
	served := httptest.NewServer(handler)
	t.Cleanup(served.Close)
	address, err := url.Parse(served.URL)
	if err != nil {
		t.Fatal(err)
	}
	fake.port = address.Port()
	return fake
}

// BuildVars returns the variables a host gives a plugin it links in, naming this host and the token.
func (f *Fake) BuildVars(token string) map[string]string {
	return map[string]string{hostcall.HostPortEnv: f.port, hostcall.PluginTokenEnv: token}
}

// RemoveIdentity removes the identity: both calls answer account.ErrNoIdentity until CreateIdentity.
func (f *Fake) RemoveIdentity() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.state = nil
}

// CreateIdentity gives the host a new identity, on a new account.
func (f *Fake) CreateIdentity() {
	f.t.Helper()
	f.setState(newState(f.t))
}

// SetIdentity gives the host the identity of a device: its record and the chain it belongs to. It fails the test for a record that is
// not of the chain.
func (f *Fake) SetIdentity(record identity.Record, chain identity.Chain) {
	f.t.Helper()
	state, err := identity.NewState(record, chain)
	if err != nil {
		f.t.Fatal(err)
	}
	f.setState(state)
}

func (f *Fake) setState(state identity.State) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.state = &state
}

// Fail makes every call fail with err, which is not account.ErrNoIdentity. A nil err ends the failure.
func (f *Fake) Fail(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failure = err
}

// FailKeyStore makes every call that reads the identity answer account.ErrKeyStore, as a host whose system keychain
// refuses, while isFailing is true.
func (f *Fake) FailKeyStore(isFailing bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.isKeyStoreFailing = isFailing
}

// CreateCount is the number of identities GetOrCreateIdentity made.
func (f *Fake) CreateCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.created
}

// ListDeletedAccounts returns the fingerprints of the accounts the plugin put as deleted.
func (f *Fake) ListDeletedAccounts() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.deleted)
}

// Public is what is public of the identity of the host now. It is the zero value where the host has none.
func (f *Fake) Public() account.PublicIdentity {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.state == nil {
		return account.PublicIdentity{}
	}
	return toPublicIdentity(*f.state)
}

// service serves the account service from the identity of the fake.
type service struct {
	numenv1connect.UnimplementedHostAccountServiceHandler

	fake *Fake
}

func (s *service) SignAsDevice(_ context.Context, req *connect.Request[v1.SignAsDeviceRequest]) (*connect.Response[v1.SignAsDeviceResponse], error) {
	f := s.fake
	state, code, err := f.read()
	if err != nil {
		return nil, err
	}
	if code != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		return connect.NewResponse(&v1.SignAsDeviceResponse{Error: code}), nil
	}
	signature := state.Record.Device.SignForPlugin(f.pluginID, req.Msg.GetMessage())
	return connect.NewResponse(&v1.SignAsDeviceResponse{Signature: signature[:]}), nil
}

func (s *service) GetPublicIdentity(_ context.Context, _ *connect.Request[v1.GetPublicIdentityRequest]) (*connect.Response[v1.GetPublicIdentityResponse], error) {
	state, code, err := s.fake.read()
	if err != nil {
		return nil, err
	}
	if code != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		return connect.NewResponse(&v1.GetPublicIdentityResponse{Error: code}), nil
	}
	public := toPublicIdentity(state)
	return connect.NewResponse(&v1.GetPublicIdentityResponse{
		AccountFingerprint: public.AccountFingerprint, DeviceFingerprint: public.DeviceFingerprint,
		DeviceSignKey: public.DeviceSignKey, Chain: public.Chain,
		KeyEpoch: public.KeyEpoch, ChainLength: public.ChainLength, IsRevoked: public.IsRevoked, IsBackedUp: public.IsBackedUp,
	}), nil
}

func (s *service) GetOrCreateIdentity(
	_ context.Context, _ *connect.Request[v1.HostAccountServiceGetOrCreateIdentityRequest],
) (*connect.Response[v1.HostAccountServiceGetOrCreateIdentityResponse], error) {
	state, code, err := s.fake.readOrCreate()
	if err != nil {
		return nil, err
	}
	if code != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		return connect.NewResponse(&v1.HostAccountServiceGetOrCreateIdentityResponse{Error: code}), nil
	}
	public := toPublicIdentity(state)
	return connect.NewResponse(&v1.HostAccountServiceGetOrCreateIdentityResponse{
		AccountFingerprint: public.AccountFingerprint, DeviceFingerprint: public.DeviceFingerprint,
		DeviceSignKey: public.DeviceSignKey, Chain: public.Chain,
		KeyEpoch: public.KeyEpoch, ChainLength: public.ChainLength, IsRevoked: public.IsRevoked, IsBackedUp: public.IsBackedUp,
	}), nil
}

func (s *service) AdoptChain(_ context.Context, req *connect.Request[v1.AdoptChainRequest]) (*connect.Response[v1.AdoptChainResponse], error) {
	f := s.fake
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.state == nil {
		return connect.NewResponse(&v1.AdoptChainResponse{Error: v1.ErrorCode_ERROR_CODE_NO_IDENTITY}), nil
	}
	adopted, ok := adoptChain(*f.state, req.Msg.GetChain())
	if !ok {
		return connect.NewResponse(&v1.AdoptChainResponse{Error: v1.ErrorCode_ERROR_CODE_INVALID_CHAIN}), nil
	}
	f.state = &adopted
	return connect.NewResponse(&v1.AdoptChainResponse{}), nil
}

func (s *service) PutAccountDeleted(_ context.Context, req *connect.Request[v1.PutAccountDeletedRequest]) (*connect.Response[v1.PutAccountDeletedResponse], error) {
	f := s.fake
	_, code, err := f.read()
	if err != nil {
		return nil, err
	}
	if code == v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.deleted = append(f.deleted, req.Msg.GetAccountFingerprint())
	}
	return connect.NewResponse(&v1.PutAccountDeletedResponse{Error: code}), nil
}

func adoptChain(state identity.State, chainBytes []byte) (identity.State, bool) {
	chain, err := identity.ParseChain(chainBytes)
	if err != nil {
		return identity.State{}, false
	}
	adopted, err := state.Adopt(chain)
	return adopted, err == nil
}

// GetChainPublish answers that no chain waits to be published.
func (s *service) GetChainPublish(context.Context, *connect.Request[v1.GetChainPublishRequest]) (*connect.Response[v1.GetChainPublishResponse], error) {
	return connect.NewResponse(&v1.GetChainPublishResponse{}), nil
}

func (f *Fake) readOrCreate() (identity.State, v1.ErrorCode, error) {
	f.t.Helper()
	state, code, err := f.read()
	if err != nil || code != v1.ErrorCode_ERROR_CODE_NO_IDENTITY {
		return state, code, err
	}
	created := newState(f.t)
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.state == nil {
		f.state = &created
		f.created++
	}
	return *f.state, v1.ErrorCode_ERROR_CODE_UNSPECIFIED, nil
}

func (f *Fake) read() (identity.State, v1.ErrorCode, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failure != nil {
		return identity.State{}, v1.ErrorCode_ERROR_CODE_UNSPECIFIED, connect.NewError(connect.CodeInternal, f.failure)
	}
	if f.isKeyStoreFailing {
		return identity.State{}, v1.ErrorCode_ERROR_CODE_KEY_STORE_FAILED, nil
	}
	if f.state == nil {
		return identity.State{}, v1.ErrorCode_ERROR_CODE_NO_IDENTITY, nil
	}
	return *f.state, v1.ErrorCode_ERROR_CODE_UNSPECIFIED, nil
}

func toPublicIdentity(state identity.State) account.PublicIdentity {
	device := state.Record.Device.Public()
	return account.PublicIdentity{
		AccountFingerprint: state.Chain.Root().Fingerprint().String(),
		DeviceFingerprint:  device.Fingerprint().String(),
		DeviceSignKey:      device.Sign,
		Chain:              state.Chain.Bytes(),
		KeyEpoch:           state.KeyEpoch(),
		ChainLength:        checkedint.ClampUint32(state.Chain.Len()),
		IsRevoked:          state.Status == identity.StatusRevoked,
		IsBackedUp:         true,
	}
}

func newState(t *testing.T) identity.State {
	t.Helper()
	words, err := identity.NewRecoveryWords(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	root, err := words.DeriveRecoveryKey()
	if err != nil {
		t.Fatal(err)
	}
	keys, err := identity.NewAccountKeys(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	device, err := identity.NewDeviceKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := clock.System{}.Now()
	chain, err := identity.NewChain(root, keys, now)
	if err != nil {
		t.Fatal(err)
	}
	chain, err = chain.AppendDevice(root, device.Public(), "Test device", now)
	if err != nil {
		t.Fatal(err)
	}
	wrapped, err := keys.WrapForDevice(device.Public())
	if err != nil {
		t.Fatal(err)
	}
	state, err := identity.NewState(identity.Record{Device: device, Wrapped: wrapped}, chain)
	if err != nil {
		t.Fatal(err)
	}
	return state
}
