package accounttest

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"slices"
	"time"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/shared/identity"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

// fakeRevoke is the revoke the host waits to publish: the identity before it, so the plugin can have it signed again with boundaries, and
// the identity after it, which the host takes once the server accepted the revoke or at once when the revoke is applied.
type fakeRevoke struct {
	before     fakeIdentity
	after      fakeIdentity
	isApplied  bool
	device     []byte
	at         time.Time
	isAnswered bool
}

// SetRevokeAnswerers names the enabled plugins with the permission identity:revoke. With the plugin of the fake among them a
// pending revoke waits for its answer. Without it a revoke is ready at once.
func (f *Fake) SetRevokeAnswerers(pluginIDs ...string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.revokeAnswerers = slices.Clone(pluginIDs)
}

// AdvanceEpoch makes the host revoke a device that never signed in: the chain of the host grows by that
// device and its revoke, and the account keys of the host are the new ones at once. The server is not notified of it
// until the plugin publishes the chain.
func (f *Fake) AdvanceEpoch() error {
	stranger, err := identity.NewDeviceKey(rand.Reader)
	if err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.record == nil {
		return errors.New("the host has no identity")
	}
	now := f.now()
	added, err := f.record.Chain.AppendDevice(f.record.root, stranger.Public(), "Stranger", now)
	if err != nil {
		return err
	}
	f.record.Chain = added
	return f.revokeLocked(stranger.Public().Sign, now, true)
}

// RevokeDevice makes the host revoke the device with the signing key, which its chain lists since the plugin adopted the chain of
// the server. The revoke waits for the plugin to publish it: the chain and the keys of the host change once the
// plugin reports the server accepted it.
func (f *Fake) RevokeDevice(deviceSignKey []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.record == nil {
		return errors.New("the host has no identity")
	}
	return f.revokeLocked(deviceSignKey, f.now(), false)
}

func (f *Fake) revokeLocked(deviceSignKey []byte, now time.Time, isApplied bool) error {
	pending := &fakeRevoke{before: *f.record, after: fakeIdentity{}, device: bytes.Clone(deviceSignKey), at: now, isApplied: isApplied, isAnswered: false}
	if err := pending.sign(nil); err != nil {
		return err
	}
	f.setRevokeLocked(pending)
	return nil
}

func (f *Fake) setRevokeLocked(pending *fakeRevoke) {
	if pending.isApplied {
		*f.record = pending.after
	}
	f.revoke = pending
}

func (r *fakeRevoke) sign(boundaries []identity.LogPosition) error {
	before := r.before
	revoked, keys, err := before.Chain.RevokeDevice(before.Device, before.keys, r.device, boundaries, rand.Reader, r.at)
	if err != nil {
		return err
	}
	wrapped, ok := revoked.GetKeyHistory().GetWrappedFor(before.Device.SignerKey())
	if !ok {
		return errors.New("the revoke holds no keys for the host")
	}
	r.after = before
	r.after.Wrapped, r.after.Chain, r.after.keys = wrapped, revoked, keys
	return nil
}

func (s *service) GetChainPublish(context.Context, *connect.Request[v1.GetChainPublishRequest]) (*connect.Response[v1.GetChainPublishResponse], error) {
	f := s.fake
	f.mu.Lock()
	defer f.mu.Unlock()
	pending := f.revoke
	if pending == nil {
		return connect.NewResponse(&v1.GetChainPublishResponse{}), nil
	}
	isAnswerDue := !pending.isAnswered && slices.Contains(f.revokeAnswerers, f.pluginID)
	return connect.NewResponse(&v1.GetChainPublishResponse{
		IsPending: true, IsReady: !isAnswerDue, IsAnswerDue: isAnswerDue, Chain: pending.after.Chain.Bytes(), RevokedDeviceSignKey: pending.device,
	}), nil
}

func (s *service) PutRevokeBoundaries(
	_ context.Context, req *connect.Request[v1.PutRevokeBoundariesRequest],
) (*connect.Response[v1.PutRevokeBoundariesResponse], error) {
	f := s.fake
	f.mu.Lock()
	defer f.mu.Unlock()
	pending := f.revoke
	if pending == nil {
		return connect.NewResponse(&v1.PutRevokeBoundariesResponse{Error: v1.ErrorCode_ERROR_CODE_NO_PENDING_REVOKE}), nil
	}
	boundaries := make([]identity.LogPosition, 0, len(req.Msg.GetBoundaries()))
	for _, position := range req.Msg.GetBoundaries() {
		boundaries = append(boundaries, identity.LogPosition{Log: position.GetLog(), Version: position.GetVersion(), Hash: [32]byte(position.GetHash())})
	}
	slices.SortFunc(boundaries, func(a, b identity.LogPosition) int { return bytes.Compare(a.Log, b.Log) })
	if err := pending.sign(boundaries); err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, err)
	}
	pending.isAnswered = true
	f.setRevokeLocked(pending)
	return connect.NewResponse(&v1.PutRevokeBoundariesResponse{Chain: pending.after.Chain.Bytes()}), nil
}

func (s *service) PutChainPublished(_ context.Context, req *connect.Request[v1.PutChainPublishedRequest]) (*connect.Response[v1.PutChainPublishedResponse], error) {
	f := s.fake
	f.mu.Lock()
	defer f.mu.Unlock()
	pending := f.revoke
	if pending == nil {
		return connect.NewResponse(&v1.PutChainPublishedResponse{Error: v1.ErrorCode_ERROR_CODE_NO_LINK}), nil
	}
	if !pending.isApplied && req.Msg.GetAccepted() {
		*f.record = pending.after
	}
	f.revoke = nil
	return connect.NewResponse(&v1.PutChainPublishedResponse{}), nil
}

func (s *service) AdoptChain(_ context.Context, req *connect.Request[v1.AdoptChainRequest]) (*connect.Response[v1.AdoptChainResponse], error) {
	f := s.fake
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.record == nil {
		return connect.NewResponse(&v1.AdoptChainResponse{Error: v1.ErrorCode_ERROR_CODE_NO_IDENTITY}), nil
	}
	chain, err := identity.ParseChain(req.Msg.GetChain())
	if err != nil || (!chain.IsExtensionOf(f.record.Chain) && !chain.IsPreferredOver(f.record.Chain)) {
		return connect.NewResponse(&v1.AdoptChainResponse{Error: v1.ErrorCode_ERROR_CODE_INVALID_CHAIN}), nil
	}
	sign := f.record.Device.SignerKey()
	if wrapped, ok := chain.GetKeyHistory().GetWrappedFor(sign); ok && chain.GetRoster().IsActive(sign) && chain.GetKeyHistory().Epoch() > f.record.Chain.GetKeyHistory().Epoch() {
		keys, err := f.record.Device.UnwrapAccountKeys(wrapped)
		if err != nil {
			return connect.NewResponse(&v1.AdoptChainResponse{Error: v1.ErrorCode_ERROR_CODE_INVALID_CHAIN}), nil
		}
		opened, ok := openKeyHistory(chain, keys)
		if !ok {
			return connect.NewResponse(&v1.AdoptChainResponse{Error: v1.ErrorCode_ERROR_CODE_INVALID_CHAIN}), nil
		}
		f.record.Wrapped, f.record.keys = wrapped, opened
	}
	f.record.Chain = chain
	return connect.NewResponse(&v1.AdoptChainResponse{}), nil
}
