// Package accounttest is a host that serves the identity of a device, for the tests of a plugin that signs in
// with it. The identity is a real record of libs/shared/identity made in memory, so a signature it makes
// verifies with identity.VerifyForPlugin.
package accounttest

import (
	"bytes"
	"context"
	"crypto/rand"
	"net/http/httptest"
	"net/url"
	"slices"
	"sync"
	"testing"
	"time"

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
	record            *fakeIdentity
	link              *fakeLink
	failure           error
	isKeyStoreFailing bool
	signed            int
	created           int
	pending           *pendingRestore
	clock             interface{ Now() time.Time }
	linkStarted       chan struct{}
	revokeAnswerers   []string
	revokeFailures    map[string]string
	staleLength       uint32

	completeHook func()
}

// SetClock makes the host read the time of the clock when it signs a revoke, instead of the machine clock.
func (f *Fake) SetClock(source interface{ Now() time.Time }) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.clock = source
}

func (f *Fake) now() time.Time {
	if f.clock != nil {
		return f.clock.Now()
	}
	return clock.System{}.Now()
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
	f.record = nil
}

// CreateIdentity gives the host a new identity, on a new account.
func (f *Fake) CreateIdentity() {
	f.t.Helper()
	record := newRecord(f.t)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.record = &record
	f.link = nil
}

// StartRestore makes the host restore the identity of the recovery words, as the window of a host does: the identity of the words
// is written at once, on a new chain, in place of one the host had, and waits to be joined to a chain of its root by a call of
// CompleteRestore. Until then the host signs and seals nothing (account.ErrRestorePending). It fails the test for words that are not
// valid.
func (f *Fake) StartRestore(words []string) {
	f.t.Helper()
	f.startRestore(newPendingRestore(f.t, words))
}

// StartRestoreAsCore is StartRestore for a host that joins the restore as the core does: the recovery key starts a new epoch of keys
// for every device of the chain.
func (f *Fake) StartRestoreAsCore(words []string) {
	f.t.Helper()
	restore := newPendingRestore(f.t, words)
	restore.rotates = true
	f.startRestore(restore)
}

func (f *Fake) startRestore(restore *pendingRestore) {
	f.t.Helper()
	restored, err := buildRestoredIdentity(restore, f.now())
	if err != nil {
		f.t.Fatal(err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.record = &restored
	f.pending = restore
}

// GetAccountKeys returns the account keys the host holds now, with the history of the earlier epochs. A test keeps them to check what a
// device that was revoked later could still open.
func (f *Fake) GetAccountKeys() (identity.AccountKeys, error) {
	keys, code, err := f.readAccountKeys()
	if err != nil {
		return identity.AccountKeys{}, err
	}
	if code == v1.ErrorCode_ERROR_CODE_NO_IDENTITY {
		return identity.AccountKeys{}, account.ErrNoIdentity
	}
	if code == v1.ErrorCode_ERROR_CODE_KEY_STORE_FAILED {
		return identity.AccountKeys{}, account.ErrKeyStore
	}
	return keys, nil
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

// SignCount is the number of signatures made.
func (f *Fake) SignCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.signed
}

// SignForPlugin signs the message with the key of the device under another plugin id, as the host signs for that plugin,
// so a test signs in as a plugin it does not run, such as Numen Account. It fails with account.ErrNoIdentity where the
// host has no identity.
func (f *Fake) SignForPlugin(pluginID string, message []byte) ([]byte, error) {
	record, code, err := f.read()
	if err != nil {
		return nil, err
	}
	if code == v1.ErrorCode_ERROR_CODE_KEY_STORE_FAILED {
		return nil, account.ErrKeyStore
	}
	if code != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		return nil, account.ErrNoIdentity
	}
	signature := record.Device.SignForPlugin(pluginID, message)
	return signature[:], nil
}

// CreateCount is the number of identities GetOrCreateIdentity made.
func (f *Fake) CreateCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.created
}

// Public is what is public of the identity of the host now. It is the zero value where the host has none.
func (f *Fake) Public() account.PublicIdentity {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.record == nil {
		return account.PublicIdentity{}
	}
	return toPublicIdentity(*f.record)
}

// service serves the account service from the identity of the fake.
type service struct {
	numenv1connect.UnimplementedHostAccountServiceHandler

	fake *Fake
}

func (s *service) SignAsDevice(_ context.Context, req *connect.Request[v1.SignAsDeviceRequest]) (*connect.Response[v1.SignAsDeviceResponse], error) {
	f := s.fake
	record, code, err := f.readIdentityAfterJoin()
	if err != nil {
		return nil, err
	}
	if code != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		return connect.NewResponse(&v1.SignAsDeviceResponse{Error: code}), nil
	}
	signature := record.Device.SignForPlugin(f.pluginID, req.Msg.GetMessage())
	f.mu.Lock()
	f.signed++
	f.mu.Unlock()
	return connect.NewResponse(&v1.SignAsDeviceResponse{Signature: signature[:]}), nil
}

func (s *service) GetPublicIdentity(_ context.Context, _ *connect.Request[v1.GetPublicIdentityRequest]) (*connect.Response[v1.GetPublicIdentityResponse], error) {
	record, code, err := s.fake.read()
	if err != nil {
		return nil, err
	}
	if code != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		return connect.NewResponse(&v1.GetPublicIdentityResponse{Error: code}), nil
	}
	public := toPublicIdentity(record)
	return connect.NewResponse(&v1.GetPublicIdentityResponse{
		AccountFingerprint: public.AccountFingerprint, DeviceFingerprint: public.DeviceFingerprint,
		DeviceSignKey: public.DeviceSignKey, Chain: public.Chain,
		KeyEpoch: public.KeyEpoch, ChainLength: public.ChainLength, IsRevoked: public.IsRevoked, IsBackedUp: public.IsBackedUp,
	}), nil
}

func (s *service) GetOrCreateIdentity(
	_ context.Context, _ *connect.Request[v1.HostAccountServiceGetOrCreateIdentityRequest],
) (*connect.Response[v1.HostAccountServiceGetOrCreateIdentityResponse], error) {
	record, code, err := s.fake.readOrCreate()
	if err != nil {
		return nil, err
	}
	if code != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		return connect.NewResponse(&v1.HostAccountServiceGetOrCreateIdentityResponse{Error: code}), nil
	}
	public := toPublicIdentity(record)
	return connect.NewResponse(&v1.HostAccountServiceGetOrCreateIdentityResponse{
		AccountFingerprint: public.AccountFingerprint, DeviceFingerprint: public.DeviceFingerprint,
		DeviceSignKey: public.DeviceSignKey, Chain: public.Chain,
		KeyEpoch: public.KeyEpoch, ChainLength: public.ChainLength, IsRevoked: public.IsRevoked, IsBackedUp: public.IsBackedUp,
	}), nil
}

// MakeBackup makes the backup of the identity GetOrCreateIdentity created, as the check of three of its words does;
// an identity the test set up some other way is backed up from the start.
func (f *Fake) MakeBackup() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.record != nil {
		f.record.isUnsaved = false
	}
}
func (f *Fake) readOrCreate() (fakeIdentity, v1.ErrorCode, error) {
	f.t.Helper()
	record, code, err := f.read()
	if err != nil || code != v1.ErrorCode_ERROR_CODE_NO_IDENTITY {
		return record, code, err
	}
	created := newRecord(f.t)
	created.isUnsaved = true
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.record == nil {
		f.record = &created
		f.created++
	}
	return *f.record, v1.ErrorCode_ERROR_CODE_UNSPECIFIED, nil
}

func (f *Fake) read() (fakeIdentity, v1.ErrorCode, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failure != nil {
		return fakeIdentity{}, v1.ErrorCode_ERROR_CODE_UNSPECIFIED, connect.NewError(connect.CodeInternal, f.failure)
	}
	if f.isKeyStoreFailing {
		return fakeIdentity{}, v1.ErrorCode_ERROR_CODE_KEY_STORE_FAILED, nil
	}
	if f.record == nil {
		return fakeIdentity{}, v1.ErrorCode_ERROR_CODE_NO_IDENTITY, nil
	}
	return *f.record, v1.ErrorCode_ERROR_CODE_UNSPECIFIED, nil
}

func toPublicIdentity(record fakeIdentity) account.PublicIdentity {
	device := record.Device.Public()
	return account.PublicIdentity{
		AccountFingerprint: record.Chain.Root().Fingerprint().String(),
		DeviceFingerprint:  device.Fingerprint().String(),
		DeviceSignKey:      device.Sign,
		Chain:              record.Chain.Bytes(),
		KeyEpoch:           record.Chain.GetKeyHistory().Epoch(),
		ChainLength:        checkedint.ClampUint32(record.Chain.Len()),
		IsRevoked:          isRevoked(record),
		IsBackedUp:         !record.isUnsaved,
	}
}

func newRecord(t *testing.T) fakeIdentity {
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
	return joinChain(t, chain, root, keys, device, now)
}

func joinChain(t *testing.T, chain identity.Chain, root identity.RecoveryKey, keys identity.AccountKeys, device identity.DeviceKey, now time.Time) fakeIdentity {
	t.Helper()
	chain, err := chain.AppendDevice(root, device.Public(), "Test device", now)
	if err != nil {
		t.Fatal(err)
	}
	wrapped, err := keys.WrapForDevice(device.Public())
	if err != nil {
		t.Fatal(err)
	}
	return fakeIdentity{Record: identity.Record{Device: device, Wrapped: wrapped}, Chain: chain, root: root, keys: keys}
}

// fakeIdentity is the identity of the fake: the record, the chain and the keys that make a revoke possible.
type fakeIdentity struct {
	identity.Record
	Chain     identity.Chain
	root      identity.RecoveryKey
	keys      identity.AccountKeys
	isUnsaved bool
}

func isRevoked(record fakeIdentity) bool {
	return slices.ContainsFunc(record.Chain.GetRoster().ListRevoked(), func(device identity.Device) bool {
		return bytes.Equal(device.Public.Sign, record.Device.SignerKey())
	})
}

// readIdentityAfterJoin reads the identity for a call that signs or seals for the plugin, which a restore whose join is pending refuses.
func (f *Fake) readIdentityAfterJoin() (fakeIdentity, v1.ErrorCode, error) {
	record, code, err := f.read()
	if err != nil || code != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		return record, code, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.pending != nil {
		return fakeIdentity{}, v1.ErrorCode_ERROR_CODE_CONFLICT, nil
	}
	return record, code, nil
}
