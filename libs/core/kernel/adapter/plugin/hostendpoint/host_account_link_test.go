package hostendpoint

import (
	"context"
	"errors"
	"testing"
	"time"

	"connectrpc.com/connect"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
	identitylib "github.com/jiva-studio/numen/libs/shared/identity"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

type linkRecorder struct {
	wait        time.Duration
	channelSize int
	blobSize    int
	err         error
}

func (r *linkRecorder) GetLinkWork(_ context.Context, _ uint64, wait time.Duration) (identitydomain.LinkWork, error) {
	r.wait = wait
	return identitydomain.LinkWork{}, r.err
}

func (r *linkRecorder) SetLinkChannel(_ context.Context, id []byte) error {
	r.channelSize = len(id)
	return r.err
}

func (r *linkRecorder) PutLinkInbound(_ context.Context, blob []byte) error {
	r.blobSize = len(blob)
	return r.err
}

func (r *linkRecorder) PutRevokeBoundaries(context.Context, string, []byte, []identitylib.LogPosition, bool) ([]byte, error) {
	return nil, r.err
}

func (r *linkRecorder) PutRevokeProgress(context.Context, []byte, identitydomain.RevokeProgress, string) error {
	return r.err
}

type chainError struct{ err error }

func (c chainError) GetChainPublish(context.Context, string) (identitydomain.ChainPublish, error) {
	return identitydomain.ChainPublish{}, c.err
}

func (c chainError) PutChainPublished(context.Context, string, bool, []byte) error { return c.err }
func (c chainError) AdoptChain(context.Context, []byte) error                      { return c.err }
func (c chainError) PutChainStale(context.Context, uint32) error                   { return c.err }

func TestLinkWaitAndPayloadLimits(t *testing.T) {
	link := &linkRecorder{}
	endpoint := &accountEndpoint{auth: &Endpoint{callers: newCallers().asCallers()}, calls: AccountCalls{Link: link}}
	ctx := t.Context()
	wait := authorizeAsA(connect.NewRequest(&v1.GetLinkWorkRequest{WaitSeconds: 90}))
	if _, err := endpoint.GetLinkWork(ctx, wait); err != nil || link.wait != 20*time.Second {
		t.Fatalf("wait = %v, error = %v, want 20s", link.wait, err)
	}
	channel := authorizeAsA(connect.NewRequest(&v1.SetLinkChannelRequest{ChannelId: make([]byte, 16)}))
	if _, err := endpoint.SetLinkChannel(ctx, channel); err != nil || link.channelSize != 16 {
		t.Fatalf("channel size = %d, error = %v, want 16", link.channelSize, err)
	}
	const limit = 256 << 10
	inbound := authorizeAsA(connect.NewRequest(&v1.PutLinkInboundRequest{Blob: make([]byte, limit)}))
	if _, err := endpoint.PutLinkInbound(ctx, inbound); err != nil || link.blobSize != limit {
		t.Fatalf("blob size = %d, error = %v, want %d", link.blobSize, err, limit)
	}
	inbound.Msg.Blob = make([]byte, limit+1)
	if _, err := endpoint.PutLinkInbound(ctx, inbound); connect.CodeOf(err) != connect.CodeInvalidArgument || link.blobSize != limit {
		t.Errorf("oversize blob: error = %v, last size = %d", err, link.blobSize)
	}
}

func TestLinkAndChainOperationErrors(t *testing.T) {
	link := &linkRecorder{err: identitydomain.ErrNoPendingRevoke}
	endpoint := &accountEndpoint{auth: &Endpoint{callers: newCallers().asCallers()}, calls: AccountCalls{Link: link, Chain: chainError{err: identitydomain.ErrNoLink}}}
	ctx := t.Context()
	progress := authorizeAsA(connect.NewRequest(&v1.PutRevokeProgressRequest{Progress: v1.RevokeProgress_REVOKE_PROGRESS_FAILED}))
	result, err := endpoint.PutRevokeProgress(ctx, progress)
	if err != nil || result.Msg.GetError() != v1.ErrorCode_ERROR_CODE_NO_PENDING_REVOKE {
		t.Errorf("progress = %v, %v, want NO_PENDING_REVOKE", result, err)
	}
	decline := authorizeAsA(connect.NewRequest(&v1.PutRevokeBoundariesRequest{IsDeclined: true}))
	boundaries, err := endpoint.PutRevokeBoundaries(ctx, decline)
	if err != nil || boundaries.Msg.GetError() != v1.ErrorCode_ERROR_CODE_NO_PENDING_REVOKE {
		t.Errorf("decline = %v, %v, want NO_PENDING_REVOKE", boundaries, err)
	}
	publish, err := endpoint.GetChainPublish(ctx, authorizeAsA(connect.NewRequest(&v1.GetChainPublishRequest{})))
	if err != nil || publish.Msg.GetError() != v1.ErrorCode_ERROR_CODE_NO_LINK {
		t.Errorf("publish = %v, %v, want NO_LINK", publish, err)
	}
	stale, err := endpoint.PutChainStale(ctx, authorizeAsA(connect.NewRequest(&v1.PutChainStaleRequest{})))
	if err != nil || stale.Msg.GetError() != v1.ErrorCode_ERROR_CODE_NO_LINK {
		t.Errorf("stale = %v, %v, want NO_LINK", stale, err)
	}
}

func TestAccountErrorsWithoutServices(t *testing.T) {
	endpoint := &accountEndpoint{auth: &Endpoint{callers: newCallers().asCallers()}}
	ctx := t.Context()
	_, sign := endpoint.SignAsDevice(ctx, authorizeAsA(connect.NewRequest(&v1.SignAsDeviceRequest{})))
	_, public := endpoint.GetPublicIdentity(ctx, authorizeAsA(connect.NewRequest(&v1.GetPublicIdentityRequest{})))
	_, identity := endpoint.GetOrCreateIdentity(ctx, authorizeAsA(connect.NewRequest(&v1.HostAccountServiceGetOrCreateIdentityRequest{})))
	_, seal := endpoint.SealData(ctx, authorizeAsA(connect.NewRequest(&v1.SealDataRequest{})))
	_, open := endpoint.OpenData(ctx, authorizeAsA(connect.NewRequest(&v1.OpenDataRequest{})))
	_, box := endpoint.OpenSealedBox(ctx, authorizeAsA(connect.NewRequest(&v1.OpenSealedBoxRequest{})))
	_, pending := endpoint.GetPendingRestore(ctx, authorizeAsA(connect.NewRequest(&v1.GetPendingRestoreRequest{})))
	_, recovery := endpoint.SignAsRecovery(ctx, authorizeAsA(connect.NewRequest(&v1.SignAsRecoveryRequest{})))
	_, restore := endpoint.CompleteRestore(ctx, authorizeAsA(connect.NewRequest(&v1.CompleteRestoreRequest{})))
	_, deletion := endpoint.PutAccountDeleted(ctx, authorizeAsA(connect.NewRequest(&v1.PutAccountDeletedRequest{})))
	checkHostCodes(t, connect.CodeUnavailable, map[string]error{
		"sign": sign, "public": public, "identity": identity, "seal": seal, "open": open, "box": box,
		"pending": pending, "recovery": recovery, "restore": restore, "deletion": deletion,
	})
}

func TestLinkErrorsWithoutServices(t *testing.T) {
	endpoint := &accountEndpoint{auth: &Endpoint{callers: newCallers().asCallers()}}
	ctx := t.Context()
	_, work := endpoint.GetLinkWork(ctx, authorizeAsA(connect.NewRequest(&v1.GetLinkWorkRequest{})))
	_, channel := endpoint.SetLinkChannel(ctx, authorizeAsA(connect.NewRequest(&v1.SetLinkChannelRequest{})))
	_, inbound := endpoint.PutLinkInbound(ctx, authorizeAsA(connect.NewRequest(&v1.PutLinkInboundRequest{})))
	_, publish := endpoint.GetChainPublish(ctx, authorizeAsA(connect.NewRequest(&v1.GetChainPublishRequest{})))
	_, publication := endpoint.PutChainPublished(ctx, authorizeAsA(connect.NewRequest(&v1.PutChainPublishedRequest{})))
	_, adopt := endpoint.AdoptChain(ctx, authorizeAsA(connect.NewRequest(&v1.AdoptChainRequest{})))
	_, stale := endpoint.PutChainStale(ctx, authorizeAsA(connect.NewRequest(&v1.PutChainStaleRequest{})))
	_, boundaries := endpoint.PutRevokeBoundaries(ctx, authorizeAsA(connect.NewRequest(&v1.PutRevokeBoundariesRequest{})))
	_, progress := endpoint.PutRevokeProgress(ctx, authorizeAsA(connect.NewRequest(&v1.PutRevokeProgressRequest{})))
	checkHostCodes(t, connect.CodeUnavailable, map[string]error{
		"work": work, "channel": channel, "inbound": inbound, "publish": publish, "publication": publication,
		"adopt": adopt, "stale": stale, "boundaries": boundaries, "progress": progress,
	})
}

func TestAccountAuthenticationBeforeServiceLookup(t *testing.T) {
	endpoint := &accountEndpoint{auth: &Endpoint{callers: newCallers().asCallers()}}
	_, sign := endpoint.SignAsDevice(t.Context(), connect.NewRequest(&v1.SignAsDeviceRequest{}))
	_, public := endpoint.GetPublicIdentity(t.Context(), connect.NewRequest(&v1.GetPublicIdentityRequest{}))
	checkHostCodes(t, connect.CodeUnauthenticated, map[string]error{"sign": sign, "public": public})
}

func TestAccountDeletionAndRestoreErrors(t *testing.T) {
	operations := &accountOperations{err: identitydomain.ErrNoIdentity}
	endpoint := &accountEndpoint{auth: &Endpoint{callers: newCallers().asCallers()}, calls: AccountCalls{Setup: operations}}
	request := authorizeAsA(connect.NewRequest(&v1.PutAccountDeletedRequest{AccountFingerprint: "account"}))
	reply, err := endpoint.PutAccountDeleted(t.Context(), request)
	if err != nil || reply == nil || reply.Msg.GetError() != v1.ErrorCode_ERROR_CODE_NO_IDENTITY {
		t.Fatalf("deletion = %v, %v, want NO_IDENTITY", reply, err)
	}
	operations.err = nil
	reply, err = endpoint.PutAccountDeleted(t.Context(), request)
	if err != nil || reply == nil || reply.Msg.GetError() != 0 {
		t.Errorf("deletion = %v, %v, want success", reply, err)
	}
	operations.err = errors.New("storage failure")
	_, err = endpoint.GetOrCreateIdentity(t.Context(), authorizeAsA(connect.NewRequest(&v1.HostAccountServiceGetOrCreateIdentityRequest{})))
	if connect.CodeOf(err) != connect.CodeInternal {
		t.Errorf("identity = %v, want internal", err)
	}
}
