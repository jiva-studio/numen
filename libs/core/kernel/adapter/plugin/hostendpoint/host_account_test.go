package hostendpoint

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"connectrpc.com/connect"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/transport"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

// accountOperations answers the identity operations the endpoint asks for and records who asked.
type accountOperations struct {
	mu        sync.Mutex
	pluginIDs []string
	messages  [][]byte
	signature []byte
	public    identitydomain.Public
	err       error

	dataContexts [][]byte
	plains       [][]byte
	chains       [][]byte
	sealed       []byte
	opened       []byte
	pending      identitydomain.PendingRestore
	recovered    []byte
	creates      int
}

func (a *accountOperations) SignAsDevice(_ context.Context, pluginID string, message []byte) ([]byte, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.pluginIDs = append(a.pluginIDs, pluginID)
	a.messages = append(a.messages, bytes.Clone(message))
	return a.signature, a.err
}

func (a *accountOperations) GetPublicIdentity(context.Context) (identitydomain.Public, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.public, a.err
}

func (a *accountOperations) GetOrCreateIdentity(context.Context) (identitydomain.Public, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.creates++
	return a.public, a.err
}

func (a *accountOperations) SealData(_ context.Context, pluginID string, dataContext, plain []byte) ([]byte, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.pluginIDs = append(a.pluginIDs, pluginID)
	a.dataContexts = append(a.dataContexts, bytes.Clone(dataContext))
	a.plains = append(a.plains, bytes.Clone(plain))
	return a.sealed, a.err
}

func (a *accountOperations) OpenData(_ context.Context, pluginID string, dataContext, sealed []byte) ([]byte, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.pluginIDs = append(a.pluginIDs, pluginID)
	a.dataContexts = append(a.dataContexts, bytes.Clone(dataContext))
	a.plains = append(a.plains, bytes.Clone(sealed))
	return a.opened, a.err
}

func (a *accountOperations) GetPendingRestore(context.Context) (identitydomain.PendingRestore, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.pending, a.err
}

func (a *accountOperations) SignAsRecovery(_ context.Context, pluginID string, message []byte) ([]byte, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.pluginIDs = append(a.pluginIDs, pluginID)
	a.messages = append(a.messages, bytes.Clone(message))
	return a.recovered, a.err
}

func (a *accountOperations) CompleteRestore(_ context.Context, pluginID string, chain []byte) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.pluginIDs = append(a.pluginIDs, pluginID)
	a.chains = append(a.chains, bytes.Clone(chain))
	return a.err
}

func (a *accountOperations) callCount() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.pluginIDs)
}

type accountHost struct {
	operations *accountOperations
	callers    *callers
	client     func(token string) numenv1connect.HostAccountServiceClient
}

func newAccountHost(t *testing.T) accountHost {
	t.Helper()
	operations := &accountOperations{
		signature: bytes.Repeat([]byte{7}, 64),
		public: identitydomain.Public{
			AccountFingerprint: "3F2A 91C0 0000 0000 0000 0000 0000 0000",
			DeviceFingerprint:  "AAAA BBBB 0000 0000 0000 0000 0000 0000",
			DeviceSignKey:      bytes.Repeat([]byte{1}, 32),
			Chain:              []byte("chain"),
			IsBackedUp:         true,
		},
	}
	fake := newCallers()
	fake.confined = true
	fake.granted = []string{manifest.PermissionIdentity, manifest.PermissionIdentityLink}
	endpoint := &Endpoint{callers: fake.asCallers()}
	calls := AccountCalls{Account: operations, Setup: operations}
	mux := http.NewServeMux()
	mux.Handle(numenv1connect.NewHostAccountServiceHandler(&accountEndpoint{auth: endpoint, calls: calls}, endpoint.newPermissionOption()))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return accountHost{operations: operations, callers: fake, client: func(token string) numenv1connect.HostAccountServiceClient {
		return numenv1connect.NewHostAccountServiceClient(server.Client(), server.URL, connect.WithInterceptors(transport.CreateAuthInterceptor(token)))
	}}
}

func TestAPluginWithTheIdentityPermissionSignsAsTheDevice(t *testing.T) {
	h := newAccountHost(t)

	response, err := h.client("token-a").SignAsDevice(t.Context(), connect.NewRequest(&v1.SignAsDeviceRequest{Message: []byte("challenge")}))
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(response.Msg.GetSignature(), h.operations.signature) {
		t.Errorf("signature = %x", response.Msg.GetSignature())
	}
	if len(h.operations.messages) != 1 || string(h.operations.messages[0]) != "challenge" {
		t.Errorf("messages signed = %q", h.operations.messages)
	}
}

func TestTheDeviceSignsForThePluginOfTheTokenAndNotOfTheRequest(t *testing.T) {
	h := newAccountHost(t)

	if _, err := h.client("token-c").SignAsDevice(t.Context(), connect.NewRequest(&v1.SignAsDeviceRequest{Message: []byte("m")})); err != nil {
		t.Fatal(err)
	}

	if len(h.operations.pluginIDs) != 1 || h.operations.pluginIDs[0] != "md.numen.c" {
		t.Errorf("plugin ids signed for = %v, want [md.numen.c]", h.operations.pluginIDs)
	}
}

func TestAPluginWithoutTheIdentityPermissionIsRefusedBothCalls(t *testing.T) {
	h := newAccountHost(t)
	h.callers.granted = []string{manifest.PermissionVaultRead}
	client := h.client("token-a")

	_, signErr := client.SignAsDevice(t.Context(), connect.NewRequest(&v1.SignAsDeviceRequest{Message: []byte("m")}))
	_, readErr := client.GetPublicIdentity(t.Context(), connect.NewRequest(&v1.GetPublicIdentityRequest{}))

	if connect.CodeOf(signErr) != connect.CodePermissionDenied || connect.CodeOf(readErr) != connect.CodePermissionDenied {
		t.Errorf("sign = %v, read = %v, want both permission denied", signErr, readErr)
	}
	if h.operations.callCount() != 0 {
		t.Error("the identity operations ran for a plugin without the permission")
	}
	if got := h.callers.checked; len(got) != 2 || got[0] != "md.numen.a identity" || got[1] != "md.numen.a identity" {
		t.Errorf("permissions checked = %v, want identity twice", got)
	}
}

func TestAnUnknownTokenIsUnauthenticatedForTheAccountCalls(t *testing.T) {
	h := newAccountHost(t)

	_, err := h.client("token-of-nobody").GetPublicIdentity(t.Context(), connect.NewRequest(&v1.GetPublicIdentityRequest{}))

	if connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Errorf("error = %v, want unauthenticated", err)
	}
}

func TestAMessageOfNoBytesOrOverTheLimitIsAnInvalidArgument(t *testing.T) {
	h := newAccountHost(t)
	client := h.client("token-a")

	for name, message := range map[string][]byte{"empty": nil, "over the limit": bytes.Repeat([]byte{1}, 4097)} {
		_, err := client.SignAsDevice(t.Context(), connect.NewRequest(&v1.SignAsDeviceRequest{Message: message}))
		if connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("%s: error = %v, want invalid argument", name, err)
		}
	}
	_, err := client.SignAsDevice(t.Context(), connect.NewRequest(&v1.SignAsDeviceRequest{Message: bytes.Repeat([]byte{1}, 4096)}))
	if err != nil {
		t.Errorf("a message of 4096 bytes: %v", err)
	}
	if h.operations.callCount() != 1 {
		t.Errorf("operations ran %d times, want once for the message within the limit", h.operations.callCount())
	}
}

func TestADeviceWithoutAnIdentityAnswersErrorCodeNoIdentity(t *testing.T) {
	h := newAccountHost(t)
	h.operations.err = identitydomain.ErrNoIdentity
	client := h.client("token-a")

	signResp, signErr := client.SignAsDevice(t.Context(), connect.NewRequest(&v1.SignAsDeviceRequest{Message: []byte("m")}))
	readResp, readErr := client.GetPublicIdentity(t.Context(), connect.NewRequest(&v1.GetPublicIdentityRequest{}))

	if signErr != nil || readErr != nil {
		t.Fatalf("sign = %v, read = %v", signErr, readErr)
	}
	if signResp.Msg.GetError() != v1.ErrorCode_ERROR_CODE_NO_IDENTITY || len(signResp.Msg.GetSignature()) != 0 {
		t.Errorf("sign = %v, want ERROR_CODE_NO_IDENTITY with empty signature", signResp.Msg)
	}
	if readResp.Msg.GetError() != v1.ErrorCode_ERROR_CODE_NO_IDENTITY || readResp.Msg.GetAccountFingerprint() != "" {
		t.Errorf("read = %v, want ERROR_CODE_NO_IDENTITY with empty fields", readResp.Msg)
	}
}

func TestAKeyStoreFailureAnswersErrorCodeKeyStoreFailed(t *testing.T) {
	h := newAccountHost(t)
	h.operations.err = fmt.Errorf("%w: read the identity: %w", identitydomain.ErrKeyStore, errors.New("the keychain is locked"))
	client := h.client("token-a")

	signResp, signErr := client.SignAsDevice(t.Context(), connect.NewRequest(&v1.SignAsDeviceRequest{Message: []byte("m")}))
	readResp, readErr := client.GetPublicIdentity(t.Context(), connect.NewRequest(&v1.GetPublicIdentityRequest{}))

	if signErr != nil || readErr != nil {
		t.Fatalf("sign = %v, read = %v", signErr, readErr)
	}
	if signResp.Msg.GetError() != v1.ErrorCode_ERROR_CODE_KEY_STORE_FAILED || len(signResp.Msg.GetSignature()) != 0 {
		t.Errorf("sign = %v, want ERROR_CODE_KEY_STORE_FAILED with empty signature", signResp.Msg)
	}
	if readResp.Msg.GetError() != v1.ErrorCode_ERROR_CODE_KEY_STORE_FAILED || readResp.Msg.GetAccountFingerprint() != "" {
		t.Errorf("read = %v, want ERROR_CODE_KEY_STORE_FAILED with empty fields", readResp.Msg)
	}
}

func TestAnUnknownFailureIsInternal(t *testing.T) {
	h := newAccountHost(t)
	h.operations.err = errors.New("the core broke")

	_, err := h.client("token-a").GetPublicIdentity(t.Context(), connect.NewRequest(&v1.GetPublicIdentityRequest{}))

	if connect.CodeOf(err) != connect.CodeInternal {
		t.Errorf("error = %v, want internal", err)
	}
}

func TestThePublicIdentityHasFingerprintsTheSignKeyAndTheChainAndNothingSecret(t *testing.T) {
	h := newAccountHost(t)

	response, err := h.client("token-a").GetPublicIdentity(t.Context(), connect.NewRequest(&v1.GetPublicIdentityRequest{}))
	if err != nil {
		t.Fatal(err)
	}

	got := response.Msg
	want := h.operations.public
	if got.GetAccountFingerprint() != want.AccountFingerprint || got.GetDeviceFingerprint() != want.DeviceFingerprint ||
		!bytes.Equal(got.GetDeviceSignKey(), want.DeviceSignKey) || !bytes.Equal(got.GetChain(), want.Chain) || !got.GetIsBackedUp() {
		t.Errorf("response = %v, want %+v", got, want)
	}
	if fields := got.ProtoReflect().Descriptor().Fields().Len(); fields != 9 {
		t.Errorf("the response has %d fields, want the 8 public ones and error", fields)
	}
}

func TestLinkChainAndRestoreCallsNeedThePermissionIdentityLinkAndNotIdentity(t *testing.T) {
	h := newAccountHost(t)
	client := h.client("token-a")
	calls := map[string]func() error{
		"GetLinkWork": func() error {
			_, err := client.GetLinkWork(t.Context(), connect.NewRequest(&v1.GetLinkWorkRequest{}))
			return err
		},
		"SetLinkChannel": func() error {
			_, err := client.SetLinkChannel(t.Context(), connect.NewRequest(&v1.SetLinkChannelRequest{ChannelId: bytes.Repeat([]byte{1}, linkChannelSize)}))
			return err
		},
		"PutLinkInbound": func() error {
			_, err := client.PutLinkInbound(t.Context(), connect.NewRequest(&v1.PutLinkInboundRequest{Blob: []byte("sealed")}))
			return err
		},
		"GetChainPublish": func() error {
			_, err := client.GetChainPublish(t.Context(), connect.NewRequest(&v1.GetChainPublishRequest{}))
			return err
		},
		"PutChainPublished": func() error {
			_, err := client.PutChainPublished(t.Context(), connect.NewRequest(&v1.PutChainPublishedRequest{}))
			return err
		},
		"AdoptChain": func() error {
			_, err := client.AdoptChain(t.Context(), connect.NewRequest(&v1.AdoptChainRequest{Chain: []byte("chain")}))
			return err
		},
		"PutRevokeProgress": func() error {
			_, err := client.PutRevokeProgress(t.Context(), connect.NewRequest(&v1.PutRevokeProgressRequest{DeviceSignKey: []byte("device"), Progress: v1.RevokeProgress_REVOKE_PROGRESS_SIGNED_OUT}))
			return err
		},
		"PutChainStale": func() error {
			_, err := client.PutChainStale(t.Context(), connect.NewRequest(&v1.PutChainStaleRequest{ChainLength: 3}))
			return err
		},
		"GetPendingRestore": func() error {
			_, err := client.GetPendingRestore(t.Context(), connect.NewRequest(&v1.GetPendingRestoreRequest{}))
			return err
		},
		"SignAsRecovery": func() error {
			_, err := client.SignAsRecovery(t.Context(), connect.NewRequest(&v1.SignAsRecoveryRequest{Message: []byte("m")}))
			return err
		},
		"CompleteRestore": func() error {
			_, err := client.CompleteRestore(t.Context(), connect.NewRequest(&v1.CompleteRestoreRequest{}))
			return err
		},
	}

	h.callers.granted = []string{manifest.PermissionIdentity}
	for name, call := range calls {
		if got := connect.CodeOf(call()); got != connect.CodePermissionDenied {
			t.Errorf("%s with identity only: code = %v, want permission denied", name, got)
		}
	}

	h.callers.granted = []string{manifest.PermissionIdentityLink}
	for name, call := range calls {
		if got := connect.CodeOf(call()); got == connect.CodePermissionDenied {
			t.Errorf("%s with identity:link: permission denied, want the call to pass the permission check", name)
		}
	}
}

func TestRevokeBoundariesNeedThePermissionIdentityRevokeAndNotIdentityLink(t *testing.T) {
	h := newAccountHost(t)
	client := h.client("token-a")
	call := func() error {
		_, err := client.PutRevokeBoundaries(t.Context(), connect.NewRequest(&v1.PutRevokeBoundariesRequest{DeviceSignKey: []byte("device")}))
		return err
	}

	h.callers.granted = []string{manifest.PermissionIdentity, manifest.PermissionIdentityLink}
	if got := connect.CodeOf(call()); got != connect.CodePermissionDenied {
		t.Errorf("with identity and identity:link: code = %v, want permission denied", got)
	}

	h.callers.granted = []string{manifest.PermissionIdentityRevoke}
	if got := connect.CodeOf(call()); got == connect.CodePermissionDenied {
		t.Error("with identity:revoke: permission denied, want the call to pass the permission check")
	}
}

func TestADeviceWhoseIdentityHasNoChainFileAnswersErrorCodeNoIdentity(t *testing.T) {
	h := newAccountHost(t)
	h.operations.err = identitydomain.ErrNoChain

	response, err := h.client("token-a").GetPublicIdentity(t.Context(), connect.NewRequest(&v1.GetPublicIdentityRequest{}))

	if err != nil {
		t.Fatalf("GetPublicIdentity() = %v", err)
	}
	if response.Msg.GetError() != v1.ErrorCode_ERROR_CODE_NO_IDENTITY {
		t.Errorf("error = %v, want ERROR_CODE_NO_IDENTITY", response.Msg.GetError())
	}
}

func TestGetOrCreateIdentityAnswersThePublicIdentityTheHostKeeps(t *testing.T) {
	h := newAccountHost(t)

	response, err := h.client("token-a").GetOrCreateIdentity(t.Context(), connect.NewRequest(&v1.HostAccountServiceGetOrCreateIdentityRequest{}))
	if err != nil {
		t.Fatal(err)
	}

	got, want := response.Msg, h.operations.public
	if got.GetAccountFingerprint() != want.AccountFingerprint || !bytes.Equal(got.GetDeviceSignKey(), want.DeviceSignKey) || !bytes.Equal(got.GetChain(), want.Chain) {
		t.Errorf("response = %v, want %+v", got, want)
	}
	if h.operations.creates != 1 {
		t.Errorf("GetOrCreateIdentity ran %d times, want 1", h.operations.creates)
	}
}

func TestGetOrCreateIdentityAnswersConflictWhileARestoreIsPending(t *testing.T) {
	h := newAccountHost(t)
	h.operations.err = identitydomain.ErrRestorePending

	response, err := h.client("token-a").GetOrCreateIdentity(t.Context(), connect.NewRequest(&v1.HostAccountServiceGetOrCreateIdentityRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	if response.Msg.GetError() != v1.ErrorCode_ERROR_CODE_CONFLICT || len(response.Msg.GetDeviceSignKey()) != 0 {
		t.Errorf("response = %v, want CONFLICT and no identity", response.Msg)
	}
}
