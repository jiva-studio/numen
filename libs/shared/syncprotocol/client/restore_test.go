package client_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	syncclient "github.com/jiva-studio/numen/libs/shared/syncprotocol/client"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/epochtrust"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1/syncv1connect"
)

type restoreStub struct {
	syncv1connect.UnimplementedRestoreServiceHandler

	mu       sync.Mutex
	headers  []http.Header
	response *syncv1.GetRestoreEpochResponse
}

func (s *restoreStub) GetRestoreEpoch(_ context.Context, req *connect.Request[syncv1.GetRestoreEpochRequest]) (*connect.Response[syncv1.GetRestoreEpochResponse], error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.headers = append(s.headers, req.Header().Clone())
	if s.response == nil {
		return nil, connect.NewError(connect.CodeUnavailable, errors.New("restore service unavailable"))
	}
	return connect.NewResponse(s.response), nil
}

func getTestNow() time.Time { return time.Unix(1_800_000_000, 0) }

func newRoot(tb testing.TB, seed byte) (ed25519.PrivateKey, ed25519.PublicKey) {
	tb.Helper()
	private := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{seed}, ed25519.SeedSize))
	public, ok := private.Public().(ed25519.PublicKey)
	if !ok {
		tb.Fatal("not an Ed25519 key")
	}
	return private, public
}

func serveRestoreStub(tb testing.TB, response *syncv1.GetRestoreEpochResponse, roots ...ed25519.PublicKey) (*restoreStub, *syncclient.RestoreClient) {
	tb.Helper()
	stub := &restoreStub{response: response}
	mux := http.NewServeMux()
	mux.Handle(syncv1connect.NewRestoreServiceHandler(stub, connect.WithInterceptors(accountprotocol.NewVersionHandlerInterceptor(accountprotocol.Version))))
	server := httptest.NewServer(mux)
	tb.Cleanup(server.Close)
	return stub, syncclient.NewRestoreClient(server.URL, http.DefaultClient, func() string { return "token-of-the-session" }, roots, getTestNow)
}

func newEpochOf(tb testing.TB, epochSeed byte) (*syncv1.GetRestoreEpochResponse, ed25519.PrivateKey, ed25519.PublicKey) {
	tb.Helper()
	root, rootPublic := newRoot(tb, 1)
	private, public := newRoot(tb, epochSeed)
	cert, err := epochtrust.SignCert(root, public, 3, getTestNow().Add(-time.Hour), getTestNow().Add(time.Hour))
	if err != nil {
		tb.Fatal(err)
	}
	id := bytes.Repeat([]byte{0x31}, 16)
	epoch := &syncv1.RestoreEpoch{Id: id, IssuedAt: 1_800_000_000, Signature: ed25519.Sign(private, syncprotocol.GetRestoreEpochMessage(id, 1_800_000_000))}
	return &syncv1.GetRestoreEpochResponse{
		EpochSignKey: public, Epoch: epoch, EpochSerial: cert.Serial, EpochNotBefore: cert.NotBefore, EpochNotAfter: cert.NotAfter,
		RootSignature: cert.RootSignature,
	}, private, rootPublic
}

func TestRestoreClientKeepsTheServiceErrorAndReturnsNoEpochOrKey(t *testing.T) {
	t.Parallel()
	_, client := serveRestoreStub(t, nil)
	epoch, key, err := client.GetRestoreEpoch(t.Context())
	if epoch != nil || key != nil || !errors.Is(err, accountprotocol.ErrUnreachable) || connect.CodeOf(err) != connect.CodeUnavailable {
		t.Errorf("GetRestoreEpoch = (%v, %x, %v), want no epoch or key and the unavailable service error", epoch, key, err)
	}
}

func TestRestoreClient_ReturnsTheEpochAndTheKeyWithTheBearerOfTheToken(t *testing.T) {
	t.Parallel()
	response, _, root := newEpochOf(t, 2)
	stub, client := serveRestoreStub(t, response, root)

	epoch, key, err := client.GetRestoreEpoch(t.Context())

	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(epoch.GetId(), response.GetEpoch().GetId()) || !bytes.Equal(key, response.GetEpochSignKey()) {
		t.Errorf("epoch %x key %x, want what the server sent", epoch.GetId(), key)
	}
	stub.mu.Lock()
	defer stub.mu.Unlock()
	if len(stub.headers) != 1 || stub.headers[0].Get("Authorization") != "Bearer token-of-the-session" {
		t.Errorf("headers = %v, want one request with the bearer", stub.headers)
	}
}

func TestRestoreClient_ReturnsNoEpochBeforeTheFirstRestore(t *testing.T) {
	t.Parallel()
	response, _, root := newEpochOf(t, 2)
	response.Epoch = nil
	_, client := serveRestoreStub(t, response, root)

	epoch, key, err := client.GetRestoreEpoch(t.Context())

	if err != nil {
		t.Fatal(err)
	}
	if epoch != nil || !bytes.Equal(key, response.GetEpochSignKey()) {
		t.Errorf("epoch %v key %x, want no epoch and the key", epoch, key)
	}
}

func TestRestoreClient_RefusesAnEpochWhoseSignatureDoesNotVerify(t *testing.T) {
	t.Parallel()
	response, _, root := newEpochOf(t, 2)
	response.Epoch.IssuedAt++
	_, client := serveRestoreStub(t, response, root)

	_, _, err := client.GetRestoreEpoch(t.Context())

	if !errors.Is(err, epochtrust.ErrUntrusted) {
		t.Errorf("GetRestoreEpoch = %v, want ErrUntrusted", err)
	}
}

func TestRestoreClient_RefusesAForgedServerKeyAtFirstUse(t *testing.T) {
	t.Parallel()
	forger, forgerPublic := newRoot(t, 7)
	id := bytes.Repeat([]byte{0x41}, 16)
	forged := &syncv1.GetRestoreEpochResponse{
		EpochSignKey: forgerPublic, Epoch: &syncv1.RestoreEpoch{Id: id, IssuedAt: 1_800_000_000, Signature: ed25519.Sign(forger, syncprotocol.GetRestoreEpochMessage(id, 1_800_000_000))},
		EpochSerial: 1, EpochNotBefore: getTestNow().Add(-time.Hour).Unix(), EpochNotAfter: getTestNow().Add(time.Hour).Unix(), RootSignature: bytes.Repeat([]byte{9}, 64),
	}
	_, root := newRoot(t, 1)
	_, client := serveRestoreStub(t, forged, root)

	epoch, key, err := client.GetRestoreEpoch(t.Context())

	if !errors.Is(err, epochtrust.ErrUntrusted) || epoch != nil || key != nil {
		t.Errorf("GetRestoreEpoch = %v %x %v, want nothing and ErrUntrusted", epoch, key, err)
	}
}

type memorySerials struct {
	highest  uint64
	issuedAt int64
}

func (m *memorySerials) ReadIssuedAt(context.Context) (int64, error) { return m.issuedAt, nil }

func (m *memorySerials) WriteIssuedAt(_ context.Context, issuedAt int64) error {
	m.issuedAt = issuedAt
	return nil
}

func (m *memorySerials) ReadSerial(context.Context) (uint64, error) { return m.highest, nil }

func (m *memorySerials) WriteSerial(_ context.Context, serial uint64) error {
	m.highest = serial
	return nil
}

func newResponseOfSerial(tb testing.TB, serial uint64) *syncv1.GetRestoreEpochResponse {
	tb.Helper()
	return newResponseIssuedAt(tb, serial, 1_800_000_000)
}

func newResponseIssuedAt(tb testing.TB, serial uint64, issuedAt int64) *syncv1.GetRestoreEpochResponse {
	tb.Helper()
	root, _ := newRoot(tb, 1)
	private, public := newRoot(tb, 2)
	cert, err := epochtrust.SignCert(root, public, serial, getTestNow().Add(-time.Hour), getTestNow().Add(time.Hour))
	if err != nil {
		tb.Fatal(err)
	}
	id := []byte("0123456789abcdef")
	return &syncv1.GetRestoreEpochResponse{
		EpochSignKey: public, EpochSerial: cert.Serial, EpochNotBefore: cert.NotBefore, EpochNotAfter: cert.NotAfter, RootSignature: cert.RootSignature,
		Epoch: &syncv1.RestoreEpoch{Id: id, IssuedAt: issuedAt, Signature: ed25519.Sign(private, syncprotocol.GetRestoreEpochMessage(id, issuedAt))},
	}
}

func TestRestoreClient_RefusesACertificateWithALowerSerialThanAnEarlierOne(t *testing.T) {
	t.Parallel()
	_, rootPublic := newRoot(t, 1)
	serials := &memorySerials{}
	stub, first := serveRestoreStub(t, newResponseOfSerial(t, 5), rootPublic)
	first.WithSerials(serials)
	if _, _, err := first.GetRestoreEpoch(t.Context()); err != nil {
		t.Fatal(err)
	}
	if serials.highest != 5 {
		t.Fatalf("kept serial = %d, want 5", serials.highest)
	}

	stub.mu.Lock()
	stub.response = newResponseOfSerial(t, 4)
	stub.mu.Unlock()
	_, _, err := first.GetRestoreEpoch(t.Context())

	if !errors.Is(err, epochtrust.ErrUntrusted) {
		t.Errorf("GetRestoreEpoch = %v, want ErrUntrusted", err)
	}
	if serials.highest != 5 {
		t.Errorf("kept serial = %d, want 5", serials.highest)
	}
}

func TestRestoreClient_RefusesAnAnnouncementOlderThanTheLastAcceptedOne(t *testing.T) {
	t.Parallel()
	_, rootPublic := newRoot(t, 1)
	serials := &memorySerials{}
	stub, client := serveRestoreStub(t, newResponseIssuedAt(t, 5, 1_800_000_500), rootPublic)
	client.WithSerials(serials)
	if _, _, err := client.GetRestoreEpoch(t.Context()); err != nil {
		t.Fatal(err)
	}

	stub.mu.Lock()
	stub.response = newResponseIssuedAt(t, 5, 1_800_000_100)
	stub.mu.Unlock()
	epoch, _, err := client.GetRestoreEpoch(t.Context())

	if !errors.Is(err, epochtrust.ErrUntrusted) || epoch != nil {
		t.Errorf("GetRestoreEpoch = %v, %v, want ErrUntrusted and no epoch for a replayed announcement", epoch, err)
	}
	if serials.issuedAt != 1_800_000_500 {
		t.Errorf("kept issued_at = %d, want 1800000500", serials.issuedAt)
	}
}

func TestRestoreClient_KeepsNoIssuedAtForAServerThatAnnouncedNothing(t *testing.T) {
	t.Parallel()
	_, rootPublic := newRoot(t, 1)
	serials := &memorySerials{}
	response := newResponseIssuedAt(t, 5, 1_800_000_500)
	response.Epoch = nil
	_, client := serveRestoreStub(t, response, rootPublic)
	client.WithSerials(serials)

	if _, _, err := client.GetRestoreEpoch(t.Context()); err != nil {
		t.Fatal(err)
	}

	if serials.issuedAt != 0 {
		t.Errorf("kept issued_at = %d, want none", serials.issuedAt)
	}
}
