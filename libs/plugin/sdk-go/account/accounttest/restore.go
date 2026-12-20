package accounttest

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/account"
	"github.com/jiva-studio/numen/libs/shared/identity"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

const maxSealPlain = 32 << 10

var errDataSize = errors.New("the data to seal has at most 32 KiB")

type pendingRestore struct {
	recovery identity.RecoveryKey
	device   identity.DeviceKey
	rotates  bool
}

func newPendingRestore(t *testing.T, words []string) *pendingRestore {
	t.Helper()
	parsed, err := identity.ParseRecoveryWords(words)
	if err != nil {
		t.Fatal(err)
	}
	recovery, err := parsed.DeriveRecoveryKey()
	if err != nil {
		t.Fatal(err)
	}
	device, err := identity.NewDeviceKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return &pendingRestore{recovery: recovery, device: device}
}

func (f *Fake) readPendingRestore() (*pendingRestore, v1.ErrorCode, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failure != nil {
		return nil, v1.ErrorCode_ERROR_CODE_UNSPECIFIED, connect.NewError(connect.CodeInternal, f.failure)
	}
	if f.pending == nil {
		return nil, v1.ErrorCode_ERROR_CODE_NO_PENDING_RESTORE, nil
	}
	return f.pending, v1.ErrorCode_ERROR_CODE_UNSPECIFIED, nil
}

func (f *Fake) readAccountKeys() (identity.AccountKeys, v1.ErrorCode, error) {
	record, code, err := f.readIdentityAfterJoin()
	if err != nil || code != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		return identity.AccountKeys{}, code, err
	}
	keys, err := record.Device.UnwrapAccountKeys(record.Wrapped)
	if err != nil {
		return identity.AccountKeys{}, v1.ErrorCode_ERROR_CODE_UNSPECIFIED, err
	}
	opened, err := record.Chain.GetKeyHistory().Open(keys)
	return opened, v1.ErrorCode_ERROR_CODE_UNSPECIFIED, err
}

func (s *service) SealData(_ context.Context, req *connect.Request[v1.SealDataRequest]) (*connect.Response[v1.SealDataResponse], error) {
	if len(req.Msg.GetPlain()) > maxSealPlain {
		return nil, connect.NewError(connect.CodeInvalidArgument, errDataSize)
	}
	keys, code, err := s.fake.readAccountKeys()
	if err != nil {
		return nil, err
	}
	if code != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		return connect.NewResponse(&v1.SealDataResponse{Error: code}), nil
	}
	sealed, err := keys.SealForPlugin(rand.Reader, s.fake.pluginID, req.Msg.GetContext(), req.Msg.GetPlain())
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	return connect.NewResponse(&v1.SealDataResponse{Sealed: sealed}), nil
}

func (s *service) OpenData(_ context.Context, req *connect.Request[v1.OpenDataRequest]) (*connect.Response[v1.OpenDataResponse], error) {
	keys, code, err := s.fake.readAccountKeys()
	if err != nil {
		return nil, err
	}
	if code != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		return connect.NewResponse(&v1.OpenDataResponse{Error: code}), nil
	}
	plain, ok := openPluginData(keys, s.fake.pluginID, req.Msg.GetContext(), req.Msg.GetSealed())
	if !ok {
		return connect.NewResponse(&v1.OpenDataResponse{Error: v1.ErrorCode_ERROR_CODE_CANNOT_OPEN}), nil
	}
	return connect.NewResponse(&v1.OpenDataResponse{Plain: plain}), nil
}

func (s *service) GetPendingRestore(context.Context, *connect.Request[v1.GetPendingRestoreRequest]) (*connect.Response[v1.GetPendingRestoreResponse], error) {
	restore, code, err := s.fake.readPendingRestore()
	if err != nil {
		return nil, err
	}
	if code != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		return connect.NewResponse(&v1.GetPendingRestoreResponse{}), nil
	}
	return connect.NewResponse(&v1.GetPendingRestoreResponse{
		IsPending:     true,
		RootSignKey:   restore.recovery.Public().Sign,
		DeviceSignKey: restore.device.Public().Sign,
	}), nil
}

func (s *service) SignAsRecovery(_ context.Context, req *connect.Request[v1.SignAsRecoveryRequest]) (*connect.Response[v1.SignAsRecoveryResponse], error) {
	restore, code, err := s.fake.readPendingRestore()
	if err != nil {
		return nil, err
	}
	if code != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		return connect.NewResponse(&v1.SignAsRecoveryResponse{Error: code}), nil
	}
	message := req.Msg.GetMessage()
	if len(message) == 0 || len(message) > 4096 {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("the message to sign has 1 to 4096 bytes"))
	}
	signature := restore.recovery.SignForRecovery(s.fake.pluginID, message)
	return connect.NewResponse(&v1.SignAsRecoveryResponse{Signature: signature[:]}), nil
}

func (s *service) CompleteRestore(_ context.Context, req *connect.Request[v1.CompleteRestoreRequest]) (*connect.Response[v1.CompleteRestoreResponse], error) {
	restore, code, err := s.fake.readPendingRestore()
	if err != nil {
		return nil, err
	}
	if code != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		return connect.NewResponse(&v1.CompleteRestoreResponse{Error: code}), nil
	}
	if s.fake.completeHook != nil {
		s.fake.completeHook()
	}
	joined, joinCode, err := joinRestore(restore, req.Msg.GetChain(), s.fake.now())
	if err != nil {
		return nil, err
	}
	if joinCode != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		return connect.NewResponse(&v1.CompleteRestoreResponse{Error: joinCode}), nil
	}
	s.fake.mu.Lock()
	defer s.fake.mu.Unlock()
	if s.fake.pending != restore {
		return connect.NewResponse(&v1.CompleteRestoreResponse{Error: v1.ErrorCode_ERROR_CODE_NO_PENDING_RESTORE}), nil
	}
	if joined != nil {
		s.fake.record = joined
	}
	s.fake.pending = nil
	return connect.NewResponse(&v1.CompleteRestoreResponse{}), nil
}

func buildRestoredIdentity(restore *pendingRestore, now time.Time) (fakeIdentity, error) {
	keys, err := identity.NewAccountKeys(rand.Reader)
	if err != nil {
		return fakeIdentity{}, err
	}
	chain, err := identity.NewChain(restore.recovery, keys, now)
	if err != nil {
		return fakeIdentity{}, err
	}
	return appendDevice(restore, chain, keys, now)
}

// joinRestore returns the identity a chain of the root makes of the restore, or nil for no chain: the restored identity stays.
func joinRestore(restore *pendingRestore, chainBytes []byte, now time.Time) (*fakeIdentity, v1.ErrorCode, error) {
	if len(chainBytes) == 0 {
		return nil, v1.ErrorCode_ERROR_CODE_UNSPECIFIED, nil
	}
	chain, keys, ok := parseRestoreChain(restore.recovery, chainBytes)
	if !ok {
		return nil, v1.ErrorCode_ERROR_CODE_INVALID_CHAIN, nil
	}
	if restore.rotates {
		joined, code, err := rotateAfterJoin(restore, chain, keys, now)
		if err != nil || code != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
			return nil, code, err
		}
		return &joined, code, nil
	}
	joined, err := appendDevice(restore, chain, keys, now)
	if err != nil {
		return nil, v1.ErrorCode_ERROR_CODE_UNSPECIFIED, err
	}
	return &joined, v1.ErrorCode_ERROR_CODE_UNSPECIFIED, nil
}

func rotateAfterJoin(restore *pendingRestore, chain identity.Chain, keys identity.AccountKeys, now time.Time) (fakeIdentity, v1.ErrorCode, error) {
	history, ok := openKeyHistory(chain, keys)
	if !ok {
		return fakeIdentity{}, v1.ErrorCode_ERROR_CODE_INVALID_CHAIN, nil
	}
	joined, err := chain.AppendDevice(restore.recovery, restore.device.Public(), "Test device", now)
	if err != nil {
		return fakeIdentity{}, v1.ErrorCode_ERROR_CODE_UNSPECIFIED, connect.NewError(connect.CodeInternal, err)
	}
	rotated, fresh, err := joined.RotateKeys(restore.recovery, history, rand.Reader, now)
	if err != nil {
		return fakeIdentity{}, v1.ErrorCode_ERROR_CODE_UNSPECIFIED, connect.NewError(connect.CodeInternal, err)
	}
	wrapped, ok := rotated.GetKeyHistory().GetWrappedFor(restore.device.SignerKey())
	if !ok {
		return fakeIdentity{}, v1.ErrorCode_ERROR_CODE_UNSPECIFIED, connect.NewError(connect.CodeInternal, errors.New("the rotation holds no keys for the device"))
	}
	return fakeIdentity{Record: identity.Record{Device: restore.device, Wrapped: wrapped}, Chain: rotated, root: restore.recovery, keys: fresh}, v1.ErrorCode_ERROR_CODE_UNSPECIFIED, nil
}

func appendDevice(restore *pendingRestore, chain identity.Chain, keys identity.AccountKeys, now time.Time) (fakeIdentity, error) {
	chain, err := chain.AppendDevice(restore.recovery, restore.device.Public(), "Test device", now)
	if err != nil {
		return fakeIdentity{}, connect.NewError(connect.CodeInternal, err)
	}
	wrapped, err := keys.WrapForDevice(restore.device.Public())
	if err != nil {
		return fakeIdentity{}, connect.NewError(connect.CodeInternal, err)
	}
	return fakeIdentity{Record: identity.Record{Device: restore.device, Wrapped: wrapped}, Chain: chain, root: restore.recovery, keys: keys}, nil
}

func (s *service) OpenSealedBox(_ context.Context, req *connect.Request[v1.OpenSealedBoxRequest]) (*connect.Response[v1.OpenSealedBoxResponse], error) {
	keys, code, err := s.fake.readAccountKeys()
	if err != nil {
		return nil, err
	}
	if code != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		return connect.NewResponse(&v1.OpenSealedBoxResponse{Error: code}), nil
	}
	plain, ok := openPluginBox(keys, s.fake.pluginID, req.Msg.GetContext(), req.Msg.GetSealed())
	if !ok {
		return connect.NewResponse(&v1.OpenSealedBoxResponse{Error: v1.ErrorCode_ERROR_CODE_CANNOT_OPEN}), nil
	}
	return connect.NewResponse(&v1.OpenSealedBoxResponse{Plain: plain}), nil
}

func openPluginData(keys identity.AccountKeys, pluginID string, dataContext, sealed []byte) ([]byte, bool) {
	plain, err := keys.OpenForPlugin(pluginID, dataContext, sealed)
	return plain, err == nil
}

func openPluginBox(keys identity.AccountKeys, pluginID string, boxContext, sealed []byte) ([]byte, bool) {
	plain, err := keys.OpenSealedBox(pluginID, boxContext, sealed)
	return plain, err == nil
}

func parseRestoreChain(recovery identity.RecoveryKey, chainBytes []byte) (identity.Chain, identity.AccountKeys, bool) {
	chain, err := identity.ParseChain(chainBytes)
	if err != nil || !bytes.Equal(chain.Root().Sign, recovery.Public().Sign) {
		return identity.Chain{}, identity.AccountKeys{}, false
	}
	keys, err := recovery.UnwrapAccountKeys(chain.GetKeyHistory().WrappedForRecovery())
	if err != nil {
		return identity.Chain{}, identity.AccountKeys{}, false
	}
	return chain, keys, true
}

func openKeyHistory(chain identity.Chain, keys identity.AccountKeys) (identity.AccountKeys, bool) {
	history, err := chain.GetKeyHistory().Open(keys)
	return history, err == nil
}

// SignRecoveryForPlugin signs the message with the recovery key of the pending restore under another plugin id, so a test reads the
// chain of the account as a plugin it does not run, such as Numen Account. It fails with account.ErrNoPendingRestore where no restore is
// pending.
func (f *Fake) SignRecoveryForPlugin(pluginID string, message []byte) ([]byte, error) {
	restore, code, err := f.readPendingRestore()
	if err != nil {
		return nil, err
	}
	if code != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		return nil, account.ErrNoPendingRestore
	}
	signature := restore.recovery.SignForRecovery(pluginID, message)
	return signature[:], nil
}
