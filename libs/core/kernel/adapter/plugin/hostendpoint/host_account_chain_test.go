package hostendpoint

import (
	"bytes"
	"context"
	"crypto/rand"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/transport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/pluginport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/devicelink"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/identity"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	identitylib "github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

type memoryKeys struct {
	mu   sync.Mutex
	keys map[string]string
}

func (s *memoryKeys) GetKey(_ context.Context, name string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if value, ok := s.keys[name]; ok {
		return value, nil
	}
	return "", plugindomain.ErrNoKey
}

func (s *memoryKeys) SetKey(_ context.Context, name, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.keys[name] = key
	return nil
}

func (s *memoryKeys) DeleteKey(_ context.Context, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.keys, name)
	return nil
}

type memoryChain struct {
	mu    sync.Mutex
	chain []byte
}

func (f *memoryChain) Read(context.Context) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.chain == nil {
		return nil, identitydomain.ErrNoChain
	}
	return append([]byte(nil), f.chain...), nil
}

func (f *memoryChain) Write(_ context.Context, chain []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.chain = append([]byte(nil), chain...)
	return nil
}

func (f *memoryChain) Delete(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.chain = nil
	return nil
}

type deviceNames struct{}

func (deviceNames) GetInstanceName() string { return "Laptop" }

// revokeSetup is a device with an account of two devices that is revoking the second one, served to a plugin by the host endpoint
// over the real use cases of the identity.
type revokeSetup struct {
	chains  *memoryChain
	client  numenv1connect.HostAccountServiceClient
	root    identitylib.RecoveryKey
	phone   identitylib.DeviceKey
	account identitylib.Chain
	clock   *testsupport.ManualClock
}

func newRevokeSetup(t *testing.T) *revokeSetup {
	t.Helper()
	clock := testsupport.NewClockAt(time.Date(2026, time.November, 23, 12, 0, 0, 0, time.UTC))
	keys, chains, progress := &memoryKeys{keys: map[string]string{}}, &memoryChain{}, identity.NewProgress()
	deps := identity.NewDeps(keys, deviceNames{}, clock, testsupport.GetMachineEntropy()).WithChains(chains).WithProgress(progress)
	words, err := identity.NewGenerateRecoveryWords(deps).Execute(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := identity.NewCreateIdentity(deps).Execute(t.Context(), words); err != nil {
		t.Fatal(err)
	}
	parsed, err := identitylib.ParseRecoveryWords(words)
	if err != nil {
		t.Fatal(err)
	}
	root, err := parsed.DeriveRecoveryKey()
	if err != nil {
		t.Fatal(err)
	}
	phone, err := identitylib.NewDeviceKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	stored, err := chains.Read(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	own, err := identitylib.ParseChain(stored)
	if err != nil {
		t.Fatal(err)
	}
	withPhone, err := own.AppendDevice(root, phone.Public(), "Phone", clock.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := chains.Write(t.Context(), withPhone.Bytes()); err != nil {
		t.Fatal(err)
	}
	links := devicelink.NewLinks()
	revoke := devicelink.NewRevokeDevice(devicelink.NewDeps(identity.NewStoredIdentity(deps), deviceNames{}, clock, testsupport.GetMachineEntropy(), links))
	if err := revoke.Execute(t.Context(), phone.Public().Fingerprint().String()); err != nil {
		t.Fatal(err)
	}
	account := identity.NewAccount(func() pluginport.KeyStore { return keys }, deviceNames{}, clock, testsupport.GetMachineEntropy(), progress, chains)
	fake := newCallers()
	fake.confined = true
	fake.granted = []string{manifest.PermissionIdentity, manifest.PermissionIdentityLink, manifest.PermissionIdentityRevoke}
	endpoint := &Endpoint{callers: fake.asCallers()}
	chain := devicelink.NewAccountLink(devicelink.NewDeps(identity.NewAccountIdentity(account), deviceNames{}, clock, testsupport.GetMachineEntropy(), links))
	calls := AccountCalls{Link: chain, Chain: chain}
	mux := http.NewServeMux()
	mux.Handle(numenv1connect.NewHostAccountServiceHandler(&accountEndpoint{auth: endpoint, calls: calls}, endpoint.newPermissionOption()))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	client := numenv1connect.NewHostAccountServiceClient(server.Client(), server.URL, connect.WithInterceptors(transport.CreateAuthInterceptor("token-a")))
	return &revokeSetup{chains: chains, client: client, root: root, phone: phone, account: withPhone, clock: clock}
}

func (s *revokeSetup) getPendingChain(t *testing.T) *v1.GetChainPublishResponse {
	t.Helper()
	answer, err := s.client.GetChainPublish(t.Context(), connect.NewRequest(&v1.GetChainPublishRequest{}))
	if err != nil {
		t.Fatalf("GetChainPublish() = %v", err)
	}
	return answer.Msg
}

func (s *revokeSetup) readChain(t *testing.T, raw []byte) identitylib.Chain {
	t.Helper()
	chain, err := identitylib.ParseChain(raw)
	if err != nil {
		t.Fatal(err)
	}
	return chain
}

func (s *revokeSetup) putPublished(t *testing.T, accepted bool, latest []byte) error {
	t.Helper()
	_, err := s.client.PutChainPublished(t.Context(), connect.NewRequest(&v1.PutChainPublishedRequest{Accepted: accepted, Latest: latest}))
	return err
}

func (s *revokeSetup) addDevice(t *testing.T, by identitylib.Signer) []byte {
	t.Helper()
	tablet, err := identitylib.NewDeviceKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	head, err := s.account.AppendDevice(by, tablet.Public(), "Tablet", s.clock.Now())
	if err != nil {
		t.Fatal(err)
	}
	return head.Bytes()
}

func TestAPluginPublishesTheChainOfARevokeAndTheCoreKeepsItOnceTheServerAcceptedIt(t *testing.T) {
	s := newRevokeSetup(t)
	pending := s.getPendingChain(t)
	if !pending.GetIsPending() || s.readChain(t, pending.GetChain()).GetRoster().IsActive(s.phone.Public().Sign) {
		t.Fatalf("pending = %v, want a chain that revokes the phone", pending)
	}
	stored, err := s.chains.Read(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !s.readChain(t, stored).GetRoster().IsActive(s.phone.Public().Sign) {
		t.Fatal("the core kept the revoke before the server accepted it")
	}

	if err := s.putPublished(t, true, nil); err != nil {
		t.Fatalf("PutChainPublished(accepted) = %v", err)
	}

	stored, err = s.chains.Read(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if s.readChain(t, stored).GetRoster().IsActive(s.phone.Public().Sign) || s.getPendingChain(t).GetIsPending() {
		t.Error("after the answer the phone is still active or the chain is still pending")
	}
}

func TestAStaleRevokeIsBuiltAgainOnTheChainOfTheServerWhenAnotherDeviceAddedADevice(t *testing.T) {
	s := newRevokeSetup(t)
	if !s.getPendingChain(t).GetIsReady() {
		t.Fatal("the revoke is not ready to go out")
	}
	head := s.addDevice(t, s.root)

	if err := s.putPublished(t, false, head); err != nil {
		t.Fatalf("PutChainPublished(stale) = %v", err)
	}

	pending := s.getPendingChain(t)
	rebuilt := s.readChain(t, pending.GetChain())
	if !pending.GetIsPending() || rebuilt.Len() <= s.readChain(t, head).Len() || rebuilt.GetRoster().IsActive(s.phone.Public().Sign) {
		t.Errorf("pending = %v, want the chain of the server with the revoke of the phone on it", pending)
	}
	if got := len(rebuilt.GetRoster().ListActive()); got != 2 {
		t.Errorf("the rebuilt chain has %d active devices, want this device and the added one", got)
	}
}

func TestARevokeIsEndedWithoutAnErrorWhenTheRevokedDeviceAddedADeviceMeanwhile(t *testing.T) {
	s := newRevokeSetup(t)
	if !s.getPendingChain(t).GetIsReady() {
		t.Fatal("the revoke is not ready to go out")
	}
	head := s.addDevice(t, s.phone)

	if err := s.putPublished(t, false, head); err != nil {
		t.Fatalf("PutChainPublished(raced) = %v, want an answer that is not a failure", err)
	}

	if s.getPendingChain(t).GetIsPending() {
		t.Error("the aborted revoke is still pending")
	}
	stored, err := s.chains.Read(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	kept := s.readChain(t, stored)
	if !kept.GetRoster().IsActive(s.phone.Public().Sign) || kept.Len() != s.readChain(t, head).Len() {
		t.Error("the core must hold the chain of the server with the phone still active")
	}
}

func TestAnAnswerWithNoRevokeWaitingAnswersErrorCodeNoLink(t *testing.T) {
	s := newRevokeSetup(t)
	if !s.getPendingChain(t).GetIsReady() {
		t.Fatal("the revoke is not ready to go out")
	}
	if err := s.putPublished(t, true, nil); err != nil {
		t.Fatal(err)
	}

	answer, err := s.client.PutChainPublished(t.Context(), connect.NewRequest(&v1.PutChainPublishedRequest{Accepted: true}))

	if err != nil {
		t.Fatalf("PutChainPublished() = %v", err)
	}
	if answer.Msg.GetError() != v1.ErrorCode_ERROR_CODE_NO_LINK {
		t.Errorf("error = %v, want ERROR_CODE_NO_LINK", answer.Msg.GetError())
	}
}

func (s *revokeSetup) putBoundaries(t *testing.T, device []byte, boundaries ...*v1.LogPosition) (*v1.PutRevokeBoundariesResponse, error) {
	t.Helper()
	answer, err := s.client.PutRevokeBoundaries(t.Context(), connect.NewRequest(&v1.PutRevokeBoundariesRequest{DeviceSignKey: device, Boundaries: boundaries}))
	if err != nil {
		return nil, err
	}
	return answer.Msg, nil
}

func TestAPluginSendsTheBoundariesOfARevokeAndTheCorePublishesTheRevokeSignedWithThem(t *testing.T) {
	s := newRevokeSetup(t)
	catalog := &v1.LogPosition{Log: []byte{0x01}, Version: 3, Hash: bytes.Repeat([]byte{3}, 32)}

	answer, err := s.putBoundaries(t, s.phone.Public().Sign, catalog)

	if err != nil {
		t.Fatalf("PutRevokeBoundaries() = %v", err)
	}
	boundaries, revoked := s.readChain(t, answer.GetChain()).GetRoster().GetBoundaries(s.phone.Public().Sign)
	if !revoked || len(boundaries) != 1 || boundaries[0].Version != 3 || boundaries[0].Hash != [32]byte(bytes.Repeat([]byte{3}, 32)) {
		t.Errorf("boundaries = %+v (revoked %v), want the catalog at version 3", boundaries, revoked)
	}
	if pending := s.getPendingChain(t); !bytes.Equal(pending.GetChain(), answer.GetChain()) {
		t.Error("the chain to publish is not the one signed with the boundaries")
	}
}

func TestBoundariesForADeviceWithNoPendingRevokeAnswerErrorCodeNoPendingRevoke(t *testing.T) {
	s := newRevokeSetup(t)
	catalog := &v1.LogPosition{Log: []byte{0x01}, Version: 3, Hash: bytes.Repeat([]byte{3}, 32)}

	answer, err := s.putBoundaries(t, s.root.SignerKey(), catalog)

	if err != nil {
		t.Fatalf("PutRevokeBoundaries() = %v", err)
	}
	if answer.GetError() != v1.ErrorCode_ERROR_CODE_NO_PENDING_REVOKE || len(answer.GetChain()) != 0 {
		t.Errorf("answer = %v, want ERROR_CODE_NO_PENDING_REVOKE with empty chain", answer)
	}
}

func TestRevokeBoundaryLogAndVersionLimits(t *testing.T) {
	hash := make([]byte, 32)
	for _, position := range []*v1.LogPosition{
		{Version: 1, Hash: hash},
		{Log: make([]byte, 33), Version: 1, Hash: hash},
		{Log: []byte{1}, Hash: hash},
		{Log: []byte{1}, Version: 1, Hash: make([]byte, 31)},
	} {
		if _, err := readBoundaries([]*v1.LogPosition{position}); connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("boundary %v: error = %v, want invalid argument", position, err)
		}
	}
	positions, err := readBoundaries([]*v1.LogPosition{{Log: make([]byte, 32), Version: 1, Hash: hash}})
	if err != nil || len(positions) != 1 || positions[0].Version != 1 {
		t.Errorf("boundary = %v, %v, want 32 byte log at version 1", positions, err)
	}
}

func TestABoundaryWithAHashThatIsNotThirtyTwoBytesIsAnInvalidArgument(t *testing.T) {
	s := newRevokeSetup(t)

	_, err := s.putBoundaries(t, s.phone.Public().Sign, &v1.LogPosition{Log: []byte{0x01}, Version: 3, Hash: []byte{3}})

	if connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Errorf("error = %v, want invalid argument", err)
	}
}

func TestAPendingRevokeNoPluginKeepsLogsForIsReadyAndNamesTheDeviceItRemoves(t *testing.T) {
	s := newRevokeSetup(t)

	pending := s.getPendingChain(t)

	if !pending.GetIsPending() || !pending.GetIsReady() || pending.GetIsBounded() || pending.GetIsAnswerDue() {
		t.Errorf("GetChainPublish() = %v, want a ready revoke no plugin bounded", pending)
	}
	if !bytes.Equal(pending.GetRevokedDeviceSignKey(), s.phone.Public().Sign) {
		t.Error("the pending revoke does not name the key of the phone")
	}
}

func TestADeclineThatCarriesBoundariesIsAnInvalidArgument(t *testing.T) {
	s := newRevokeSetup(t)
	catalog := &v1.LogPosition{Log: []byte{0x01}, Version: 3, Hash: bytes.Repeat([]byte{3}, 32)}

	_, err := s.client.PutRevokeBoundaries(t.Context(), connect.NewRequest(&v1.PutRevokeBoundariesRequest{
		DeviceSignKey: s.phone.Public().Sign, Boundaries: []*v1.LogPosition{catalog}, IsDeclined: true,
	}))

	if connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Errorf("error = %v, want invalid argument", err)
	}
}

func TestTheProgressOfARevokeReachesTheCourier(t *testing.T) {
	s := newRevokeSetup(t)

	answer, err := s.client.PutRevokeProgress(t.Context(), connect.NewRequest(&v1.PutRevokeProgressRequest{
		DeviceSignKey: s.phone.Public().Sign, Progress: v1.RevokeProgress_REVOKE_PROGRESS_HELD,
	}))

	if err != nil || answer.Msg.GetError() != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		t.Fatalf("PutRevokeProgress() = %v, %v", answer, err)
	}
	if got := s.getPendingChain(t).GetRevokeProgress(); got != v1.RevokeProgress_REVOKE_PROGRESS_HELD {
		t.Errorf("revoke progress = %v, want held", got)
	}
}

func TestAnUnknownRevokeProgressIsAnInvalidArgument(t *testing.T) {
	s := newRevokeSetup(t)

	_, err := s.client.PutRevokeProgress(t.Context(), connect.NewRequest(&v1.PutRevokeProgressRequest{DeviceSignKey: s.phone.Public().Sign}))

	if connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Errorf("error = %v, want invalid argument", err)
	}
}

func TestAFailedRevokeEndsAndALongReasonIsAnInvalidArgument(t *testing.T) {
	s := newRevokeSetup(t)
	failed := func(detail string) (*connect.Response[v1.PutRevokeProgressResponse], error) {
		return s.client.PutRevokeProgress(t.Context(), connect.NewRequest(&v1.PutRevokeProgressRequest{
			DeviceSignKey: s.phone.Public().Sign, Progress: v1.RevokeProgress_REVOKE_PROGRESS_FAILED, Detail: detail,
		}))
	}

	if _, err := failed(strings.Repeat("a", 501)); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Errorf("a reason of %d characters: error = %v, want invalid argument", 501, err)
	}
	if _, err := failed(strings.Repeat("é", 500)); err != nil {
		t.Fatal(err)
	}
	if s.getPendingChain(t).GetIsPending() {
		t.Error("the failed revoke is still pending")
	}
}

func TestALongerChainOfTheServerIsShownToTheCourierUntilOneIsAdopted(t *testing.T) {
	s := newRevokeSetup(t)
	length := checkedint.ClampUint32(s.account.Len() + 1)

	answer, err := s.client.PutChainStale(t.Context(), connect.NewRequest(&v1.PutChainStaleRequest{ChainLength: length}))

	if err != nil || answer.Msg.GetError() != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		t.Fatalf("PutChainStale() = %v, %v", answer, err)
	}
	if got := s.getPendingChain(t).GetStaleChainLength(); got != length {
		t.Errorf("stale chain length = %d, want %d", got, length)
	}
}
