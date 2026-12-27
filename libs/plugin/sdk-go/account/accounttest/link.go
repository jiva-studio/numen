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

const (
	channelSize = 16
	maxWait     = 20 * time.Second
)

type fakeBlob struct {
	version uint64
	body    []byte
}

// fakeLink is the link the host of the fake has in progress, as the courier sees it.
type fakeLink struct {
	version      uint64
	wantsChannel bool
	channel      []byte
	isClosed     bool
	isJoined     bool
	outbound     []fakeBlob
	inbound      chan []byte
	changed      chan struct{}
	pending      *identity.Chain
	revoke       *fakeRevoke
	server       string
}

// fakeRevoke is the revoke the host waits to publish: the identity before it, so the plugin can have it signed again with boundaries, and
// the identity after it, which the host takes once the server accepted the revoke or at once when the revoke is applied.
type fakeRevoke struct {
	before      fakeIdentity
	after       fakeIdentity
	isApplied   bool
	device      []byte
	at          time.Time
	answers     map[string]fakeAnswer
	isSignedOut bool
	isHeld      bool
}

// fakeAnswer is the answer of one plugin to the pending revoke.
type fakeAnswer struct {
	boundaries []identity.LogPosition
	isDeclined bool
}

func newFakeLink() *fakeLink {
	return &fakeLink{wantsChannel: true, inbound: make(chan []byte, 64), changed: make(chan struct{})}
}

func (f *Fake) setLink(l *fakeLink) {
	if f.link != nil {
		close(f.link.changed)
	}
	if f.linkStarted != nil {
		close(f.linkStarted)
		f.linkStarted = nil
	}
	f.link = l
}

func (l *fakeLink) bump() uint64 {
	l.version++
	close(l.changed)
	l.changed = make(chan struct{})
	return l.version
}

// ShowLink makes the host start a link in mode show, as the window of a host does.
func (f *Fake) ShowLink() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.link != nil && f.link.isClosed {
		f.link = nil
	}
	if f.link != nil {
		return errors.New("a link is already in progress")
	}
	f.setLink(newFakeLink())
	f.link.bump()
	return nil
}

// ScanLink makes the host start a link in mode scan over the channel, as a QR code that names the server would.
func (f *Fake) ScanLink(channel []byte, server string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.link != nil && !f.link.isClosed {
		return errors.New("a link is already in progress")
	}
	f.setLink(newFakeLink())
	f.link.wantsChannel = false
	f.link.channel = append([]byte(nil), channel...)
	f.link.server = server
	f.link.bump()
	return nil
}

// WaitLinkChannel blocks until the courier gave the link its channel, and returns the channel.
func (f *Fake) WaitLinkChannel(ctx context.Context) ([]byte, error) {
	for {
		f.mu.Lock()
		link := f.link
		if link == nil {
			f.mu.Unlock()
			return nil, errors.New("no link is in progress")
		}
		channel, changed := link.channel, link.changed
		f.mu.Unlock()
		if channel != nil {
			return channel, nil
		}
		select {
		case <-changed:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

// QueueLinkOutbound makes the core of the host hand the blob to the courier as a message for the other side.
func (f *Fake) QueueLinkOutbound(blob []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.link == nil {
		return errors.New("no link is in progress")
	}
	f.link.outbound = append(f.link.outbound, fakeBlob{version: f.link.bump(), body: append([]byte(nil), blob...)})
	return nil
}

// WaitLinkInbound blocks until the courier passed a message of the other side, and returns it.
func (f *Fake) WaitLinkInbound(ctx context.Context) ([]byte, error) {
	f.mu.Lock()
	link := f.link
	f.mu.Unlock()
	if link == nil {
		return nil, errors.New("no link is in progress")
	}
	select {
	case blob := <-link.inbound:
		return blob, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// CloseLink makes the core end the link, so the next work says the channel is closed.
func (f *Fake) CloseLink() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.link == nil {
		return errors.New("no link is in progress")
	}
	f.link.isClosed = true
	f.link.bump()
	return nil
}

// JoinLink makes this device join the account of the link in progress, as the person confirming the account does, so the next work
// says the device joined.
func (f *Fake) JoinLink() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.link == nil {
		return errors.New("no link is in progress")
	}
	f.link.isJoined = true
	f.link.bump()
	return nil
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
// the server. As in the core, the revoke waits for the plugin to publish it: the chain and the keys of the host change once the
// plugin reports the server accepted it.
func (f *Fake) RevokeDevice(deviceSignKey []byte) error {
	return f.RevokeDeviceAt(deviceSignKey, f.now())
}

func (f *Fake) RevokeDeviceAt(deviceSignKey []byte, at time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.record == nil {
		return errors.New("the host has no identity")
	}
	return f.revokeLocked(deviceSignKey, at, false)
}

func (f *Fake) revokeLocked(deviceSignKey []byte, now time.Time, isApplied bool) error {
	pending := &fakeRevoke{before: *f.record, after: fakeIdentity{}, device: append([]byte(nil), deviceSignKey...), at: now, isApplied: isApplied, answers: map[string]fakeAnswer{}}
	delete(f.revokeFailures, string(deviceSignKey))
	if err := pending.sign(nil); err != nil {
		return err
	}
	if f.link == nil {
		f.setLink(newFakeLink())
		f.link.wantsChannel = false
		f.link.isClosed = true
	}
	f.link.revoke = pending
	f.putRevokeLocked()
	return nil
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

func (f *Fake) putRevokeLocked() {
	pending := f.link.revoke
	if pending.isApplied {
		*f.record = pending.after
	}
	f.link.pending = &pending.after.Chain
	f.link.bump()
}

func (s *service) GetLinkWork(ctx context.Context, req *connect.Request[v1.GetLinkWorkRequest]) (*connect.Response[v1.GetLinkWorkResponse], error) {
	wait := min(time.Duration(req.Msg.GetWaitSeconds())*time.Second, maxWait)
	timeout := time.After(wait)
	for {
		response, changed := s.fake.readWork(req.Msg.GetSinceVersion())
		if response.GetVersion() != req.Msg.GetSinceVersion() || wait <= 0 {
			return connect.NewResponse(response), nil
		}
		select {
		case <-changed:
		case <-timeout:
			response, _ = s.fake.readWork(req.Msg.GetSinceVersion())
			return connect.NewResponse(response), nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

func (f *Fake) readWork(since uint64) (*v1.GetLinkWorkResponse, <-chan struct{}) {
	f.mu.Lock()
	defer f.mu.Unlock()
	link := f.link
	if link == nil {
		if f.linkStarted == nil {
			f.linkStarted = make(chan struct{})
		}
		return &v1.GetLinkWorkResponse{}, f.linkStarted
	}
	kept := link.outbound[:0]
	for _, blob := range link.outbound {
		if blob.version > since {
			kept = append(kept, blob)
		}
	}
	link.outbound = kept
	response := &v1.GetLinkWorkResponse{
		Version: link.version, IsActive: !link.isClosed || len(kept) > 0, WantsChannel: link.wantsChannel,
		ChannelId: link.channel, IsClosed: link.isClosed, IsJoined: link.isJoined, Server: link.server,
	}
	for _, blob := range kept {
		response.Outbound = append(response.Outbound, blob.body)
	}
	return response, link.changed
}

func (s *service) SetLinkChannel(_ context.Context, req *connect.Request[v1.SetLinkChannelRequest]) (*connect.Response[v1.SetLinkChannelResponse], error) {
	f := s.fake
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.link == nil || !f.link.wantsChannel || len(req.Msg.GetChannelId()) != channelSize {
		return connect.NewResponse(&v1.SetLinkChannelResponse{Error: v1.ErrorCode_ERROR_CODE_NO_LINK}), nil
	}
	f.link.channel = append([]byte(nil), req.Msg.GetChannelId()...)
	f.link.wantsChannel = false
	f.link.bump()
	return connect.NewResponse(&v1.SetLinkChannelResponse{}), nil
}

func (s *service) PutLinkInbound(_ context.Context, req *connect.Request[v1.PutLinkInboundRequest]) (*connect.Response[v1.PutLinkInboundResponse], error) {
	f := s.fake
	f.mu.Lock()
	link := f.link
	f.mu.Unlock()
	if link == nil || link.isClosed {
		return connect.NewResponse(&v1.PutLinkInboundResponse{Error: v1.ErrorCode_ERROR_CODE_NO_LINK}), nil
	}
	select {
	case link.inbound <- append([]byte(nil), req.Msg.GetBlob()...):
	default:
	}
	return connect.NewResponse(&v1.PutLinkInboundResponse{}), nil
}

func (s *service) GetChainPublish(context.Context, *connect.Request[v1.GetChainPublishRequest]) (*connect.Response[v1.GetChainPublishResponse], error) {
	f := s.fake
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.link == nil || f.link.pending == nil {
		return connect.NewResponse(&v1.GetChainPublishResponse{StaleChainLength: f.staleLength}), nil
	}
	response := &v1.GetChainPublishResponse{IsPending: true, IsReady: true, Chain: f.link.pending.Bytes(), StaleChainLength: f.staleLength}
	if pending := f.link.revoke; pending != nil {
		_, isAnswered := pending.answers[f.pluginID]
		response.RevokedDeviceSignKey = pending.device
		response.IsReady, response.IsBounded = pending.isAnsweredBy(f.revokeAnswerers), pending.isBounded()
		response.IsAnswerDue = !isAnswered && slices.Contains(f.revokeAnswerers, f.pluginID)
		response.RevokeProgress = pending.getProgressCode()
	}
	return connect.NewResponse(response), nil
}

func (s *service) PutChainPublished(_ context.Context, req *connect.Request[v1.PutChainPublishedRequest]) (*connect.Response[v1.PutChainPublishedResponse], error) {
	f := s.fake
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.link == nil || f.link.pending == nil {
		return connect.NewResponse(&v1.PutChainPublishedResponse{Error: v1.ErrorCode_ERROR_CODE_NO_LINK}), nil
	}
	if pending := f.link.revoke; pending != nil && !pending.isApplied && req.Msg.GetAccepted() {
		*f.record = pending.after
	}
	f.link.pending = nil
	f.link.revoke = nil
	f.link.bump()
	return connect.NewResponse(&v1.PutChainPublishedResponse{}), nil
}

func (s *service) AdoptChain(_ context.Context, req *connect.Request[v1.AdoptChainRequest]) (*connect.Response[v1.AdoptChainResponse], error) {
	f := s.fake
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.record == nil {
		return connect.NewResponse(&v1.AdoptChainResponse{Error: v1.ErrorCode_ERROR_CODE_NO_IDENTITY}), nil
	}
	f.staleLength = 0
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

// AddDeviceAt makes the host add a device that it signs itself, as a device does when it links another one. The server is not
// notified of it until the plugin publishes the chain.
func (f *Fake) AddDeviceAt(device identity.DevicePublicKey, name string, at time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.record == nil {
		return errors.New("the host has no identity")
	}
	added, err := f.record.Chain.AppendDevice(f.record.Device, device, name, at)
	if err != nil {
		return err
	}
	f.record.Chain = added
	if f.link == nil {
		f.setLink(newFakeLink())
		f.link.wantsChannel = false
		f.link.isClosed = true
	}
	f.link.pending, f.link.revoke = &added, nil
	f.link.bump()
	return nil
}

func (s *service) PutRevokeBoundaries(
	_ context.Context, req *connect.Request[v1.PutRevokeBoundariesRequest],
) (*connect.Response[v1.PutRevokeBoundariesResponse], error) {
	f := s.fake
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.link == nil || f.link.revoke == nil || !bytes.Equal(f.link.revoke.device, req.Msg.GetDeviceSignKey()) {
		return connect.NewResponse(&v1.PutRevokeBoundariesResponse{Error: v1.ErrorCode_ERROR_CODE_NO_PENDING_REVOKE}), nil
	}
	boundaries := make([]identity.LogPosition, 0, len(req.Msg.GetBoundaries()))
	for _, position := range req.Msg.GetBoundaries() {
		if len(position.GetHash()) != len(identity.LogPosition{}.Hash) {
			return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("invalid boundary"))
		}
		boundaries = append(boundaries, identity.LogPosition{Log: position.GetLog(), Version: position.GetVersion(), Hash: [32]byte(position.GetHash())})
	}
	if req.Msg.GetIsDeclined() && len(boundaries) > 0 {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("a declined revoke carries no boundaries"))
	}
	if err := f.answerRevokeLocked(f.pluginID, fakeAnswer{boundaries: boundaries, isDeclined: req.Msg.GetIsDeclined()}); err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, err)
	}
	return connect.NewResponse(&v1.PutRevokeBoundariesResponse{Chain: f.link.pending.Bytes()}), nil
}
