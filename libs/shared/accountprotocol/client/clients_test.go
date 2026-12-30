package client_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync"
	"syscall"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	accountclient "github.com/jiva-studio/numen/libs/shared/accountprotocol/client"
	accountv1 "github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1"
	"github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1/accountv1connect"
)

type stubServer struct {
	accountv1connect.UnimplementedAccountServiceHandler

	mu         sync.Mutex
	headers    []http.Header
	fail       error
	chain      []byte
	heads      []*accountv1.LogHead
	asked      [][]byte
	ended      [][]byte
	backedUpAt int64
	isDeleted  bool
}

func (s *stubServer) record(header http.Header) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.headers = append(s.headers, header.Clone())
	return s.fail
}

func (s *stubServer) calls() []http.Header {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]http.Header(nil), s.headers...)
}

func (s *stubServer) GetAccountChain(_ context.Context, req *connect.Request[accountv1.GetAccountChainRequest]) (*connect.Response[accountv1.GetAccountChainResponse], error) {
	if err := s.record(req.Header()); err != nil {
		return nil, err
	}
	return connect.NewResponse(&accountv1.GetAccountChainResponse{Chain: s.chain}), nil
}

func (s *stubServer) GetAccountChainByRoot(_ context.Context, req *connect.Request[accountv1.GetAccountChainByRootRequest]) (*connect.Response[accountv1.GetAccountChainByRootResponse], error) {
	if err := s.record(req.Header()); err != nil {
		return nil, err
	}
	return connect.NewResponse(&accountv1.GetAccountChainByRootResponse{Found: len(s.chain) > 0, Chain: s.chain, IsDeleted: s.isDeleted}), nil
}

func (s *stubServer) AppendChain(_ context.Context, req *connect.Request[accountv1.AppendChainRequest]) (*connect.Response[accountv1.AppendChainResponse], error) {
	if err := s.record(req.Header()); err != nil {
		return nil, err
	}
	return connect.NewResponse(&accountv1.AppendChainResponse{Accepted: true, Chain: req.Msg.GetChain()}), nil
}

func (s *stubServer) GetRevokeBoundaries(_ context.Context, req *connect.Request[accountv1.GetRevokeBoundariesRequest]) (*connect.Response[accountv1.GetRevokeBoundariesResponse], error) {
	if err := s.record(req.Header()); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.asked = append(s.asked, req.Msg.GetDeviceSignKey())
	return connect.NewResponse(&accountv1.GetRevokeBoundariesResponse{Heads: s.heads}), nil
}

func (s *stubServer) EndDeviceSessions(_ context.Context, req *connect.Request[accountv1.EndDeviceSessionsRequest]) (*connect.Response[accountv1.EndDeviceSessionsResponse], error) {
	if err := s.record(req.Header()); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ended = append(s.ended, req.Msg.GetDeviceSignKey())
	return connect.NewResponse(&accountv1.EndDeviceSessionsResponse{}), nil
}

func (s *stubServer) GetAccount(_ context.Context, req *connect.Request[accountv1.GetAccountRequest]) (*connect.Response[accountv1.GetAccountResponse], error) {
	if err := s.record(req.Header()); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return connect.NewResponse(&accountv1.GetAccountResponse{BackedUpAt: s.backedUpAt}), nil
}

func (s *stubServer) MarkBackedUp(_ context.Context, req *connect.Request[accountv1.MarkBackedUpRequest]) (*connect.Response[accountv1.MarkBackedUpResponse], error) {
	if err := s.record(req.Header()); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.backedUpAt == 0 {
		s.backedUpAt = 1_800_000_000
	}
	return connect.NewResponse(&accountv1.MarkBackedUpResponse{BackedUpAt: s.backedUpAt}), nil
}

func (s *stubServer) DeleteAccount(_ context.Context, req *connect.Request[accountv1.DeleteAccountRequest]) (*connect.Response[accountv1.DeleteAccountResponse], error) {
	if err := s.record(req.Header()); err != nil {
		return nil, err
	}
	return connect.NewResponse(&accountv1.DeleteAccountResponse{DeleteAt: 1_800_000_000}), nil
}

func (s *stubServer) ExportAccount(_ context.Context, req *connect.Request[accountv1.ExportAccountRequest], stream *connect.ServerStream[accountv1.ExportAccountResponse]) error {
	if err := s.record(req.Header()); err != nil {
		return err
	}
	for _, part := range []string{`{"vau`, `lts"`, `:[]}`} {
		if err := stream.Send(&accountv1.ExportAccountResponse{Data: []byte(part)}); err != nil {
			return err
		}
	}
	return nil
}

func serveStub(tb testing.TB, serverVersion uint32) (*stubServer, string) {
	tb.Helper()
	stub := &stubServer{}
	mux := http.NewServeMux()
	mux.Handle(accountv1connect.NewAccountServiceHandler(stub, connect.WithInterceptors(accountprotocol.NewVersionHandlerInterceptor(serverVersion))))
	server := httptest.NewServer(mux)
	tb.Cleanup(server.Close)
	return stub, server.URL
}

func callEveryAccountMethod(ctx context.Context, account *accountclient.AccountClient) map[string]error {
	key := bytes.Repeat([]byte{3}, 32)
	errs := map[string]error{}
	_, errs["GetAccountChain"] = account.GetAccountChain(ctx)
	_, errs["GetAccountChainByRoot"] = account.GetAccountChainByRoot(ctx, bytes.Repeat([]byte{1}, 16), key, bytes.Repeat([]byte{8}, 64))
	_, errs["AppendChain"] = account.AppendChain(ctx, []byte("chain"))
	_, errs["GetRevokeBoundaries"] = account.GetRevokeBoundaries(ctx, key)
	errs["EndDeviceSessions"] = account.EndDeviceSessions(ctx, key)
	_, errs["GetAccount"] = account.GetAccount(ctx)
	_, errs["MarkBackedUp"] = account.MarkBackedUp(ctx)
	errs["DeleteAccount"] = account.DeleteAccount(ctx, bytes.Repeat([]byte{1}, 16), bytes.Repeat([]byte{8}, 64))
	_, errs["ExportAccount"] = account.ExportAccount(ctx)
	return errs
}

func TestAccountClientSendsTheVersionAndTheBearerOfTheTokenInEachRequest(t *testing.T) {
	t.Parallel()
	stub, address := serveStub(t, accountprotocol.Version)

	errs := callEveryAccountMethod(t.Context(), accountclient.NewAccountClient(address, http.DefaultClient, func() string { return "token-of-the-session" }))

	for name, err := range errs {
		if err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	calls := stub.calls()
	if len(calls) != len(errs) {
		t.Fatalf("the server saw %d requests, want %d", len(calls), len(errs))
	}
	for i, header := range calls {
		if got := header.Get("Authorization"); got != "Bearer token-of-the-session" {
			t.Errorf("request %d: Authorization = %q, want the bearer of the token", i, got)
		}
		if got := header.Get(accountprotocol.HeaderVersion); got != "2" {
			t.Errorf("request %d: %s = %q, want 2", i, accountprotocol.HeaderVersion, got)
		}
	}
}

func TestAccountClientReadsTheTokenAtEachCall(t *testing.T) {
	t.Parallel()
	stub, address := serveStub(t, accountprotocol.Version)
	var mu sync.Mutex
	token := "first"
	account := accountclient.NewAccountClient(address, http.DefaultClient, func() string {
		mu.Lock()
		defer mu.Unlock()
		return token
	})

	if _, err := account.GetAccountChain(t.Context()); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	token = "second"
	mu.Unlock()
	if _, err := account.GetAccountChain(t.Context()); err != nil {
		t.Fatal(err)
	}

	calls := stub.calls()
	if len(calls) != 2 || calls[0].Get("Authorization") != "Bearer first" || calls[1].Get("Authorization") != "Bearer second" {
		t.Errorf("authorization headers = %v, want the first token and then the second", calls)
	}
}

func TestAccountClientReportsAServerOfAnotherVersionAsUpdateRequired(t *testing.T) {
	t.Parallel()
	stub, address := serveStub(t, accountprotocol.Version+1)

	for name, err := range callEveryAccountMethod(t.Context(), accountclient.NewAccountClient(address, http.DefaultClient, func() string { return "t" })) {
		if !errors.Is(err, accountprotocol.ErrUpdateRequired) {
			t.Errorf("%s: error = %v, want ErrUpdateRequired", name, err)
		}
	}
	if got := stub.calls(); len(got) != 0 {
		t.Errorf("the server ran %d calls, want none", len(got))
	}
}

func TestAccountClientMapsServerFailuresToTheErrorsOfThePackage(t *testing.T) {
	t.Parallel()
	for name, one := range map[string]struct {
		err  error
		want error
	}{
		"unauthenticated": {err: connect.NewError(connect.CodeUnauthenticated, errors.New("no")), want: accountprotocol.ErrUnauthenticated},
		"unavailable":     {err: connect.NewError(connect.CodeUnavailable, errors.New("down")), want: accountprotocol.ErrUnreachable},
		"deadline":        {err: connect.NewError(connect.CodeDeadlineExceeded, errors.New("slow")), want: accountprotocol.ErrUnreachable},
		"permission":      {err: connect.NewError(connect.CodePermissionDenied, errors.New("another sign-in")), want: accountprotocol.ErrWriteNotAllowed},
	} {
		stub, address := serveStub(t, accountprotocol.Version)
		stub.fail = one.err

		for method, got := range callEveryAccountMethod(t.Context(), accountclient.NewAccountClient(address, http.DefaultClient, func() string { return "t" })) {
			if !errors.Is(got, one.want) {
				t.Errorf("%s of %s: error = %v, want %v", method, name, got, one.want)
			}
		}
	}
}

func TestAPermissionDeniedWithTheRestrictionDetailIsNotWriteNotAllowed(t *testing.T) {
	t.Parallel()
	detail, err := connect.NewErrorDetail(&accountv1.AccountRestricted{Kind: accountv1.AccountRestrictionKind_ACCOUNT_RESTRICTION_KIND_READ_ONLY, ReasonCode: "abuse_review"})
	if err != nil {
		t.Fatal(err)
	}
	restricted := connect.NewError(connect.CodePermissionDenied, errors.New("account_restricted: read_only: abuse_review"))
	restricted.AddDetail(detail)
	stub, address := serveStub(t, accountprotocol.Version)
	stub.fail = restricted

	for method, got := range callEveryAccountMethod(t.Context(), accountclient.NewAccountClient(address, http.DefaultClient, func() string { return "t" })) {
		restrictedErr, isRestricted := errors.AsType[accountprotocol.AccountRestrictedError](got)
		if !isRestricted || restrictedErr.Kind != accountv1.AccountRestrictionKind_ACCOUNT_RESTRICTION_KIND_READ_ONLY || restrictedErr.ReasonCode != "abuse_review" {
			t.Errorf("%s: error = %v, want AccountRestrictedError read only and abuse_review", method, got)
		}
		if errors.Is(got, accountprotocol.ErrWriteNotAllowed) {
			t.Errorf("%s: error = %v, want no ErrWriteNotAllowed", method, got)
		}
	}
}

func TestGetAccountChainByRootReportsWhetherTheAccountExists(t *testing.T) {
	t.Parallel()
	stub, address := serveStub(t, accountprotocol.Version)
	account := accountclient.NewAccountClient(address, http.DefaultClient, func() string { return "" })
	id, root, signature := bytes.Repeat([]byte{1}, 16), bytes.Repeat([]byte{3}, 32), bytes.Repeat([]byte{8}, 64)

	unknown, err := account.GetAccountChainByRoot(t.Context(), id, root, signature)
	if err != nil || unknown.IsFound || unknown.IsDeleted || len(unknown.Chain) != 0 {
		t.Errorf("unknown root: %+v, error = %v, want none", unknown, err)
	}
	stub.isDeleted = true
	deleted, err := account.GetAccountChainByRoot(t.Context(), id, root, signature)
	if err != nil || deleted.IsFound || !deleted.IsDeleted {
		t.Errorf("root of a deleted account: %+v, error = %v, want it deleted", deleted, err)
	}
	stub.isDeleted, stub.chain = false, []byte("chain bytes")
	known, err := account.GetAccountChainByRoot(t.Context(), id, root, signature)
	if err != nil || !known.IsFound || known.IsDeleted || string(known.Chain) != "chain bytes" {
		t.Errorf("known root: %+v, error = %v, want the chain", known, err)
	}
}

func TestGetAccountChainReturnsTheChainOfTheSession(t *testing.T) {
	t.Parallel()
	stub, address := serveStub(t, accountprotocol.Version)
	stub.chain = []byte("chain bytes")

	chain, err := accountclient.NewAccountClient(address, http.DefaultClient, func() string { return "t" }).GetAccountChain(t.Context())

	if err != nil || string(chain) != "chain bytes" {
		t.Errorf("chain = %q, error = %v, want the chain", chain, err)
	}
}

func TestGetRevokeBoundariesReturnsTheHeadOfEachLogTheDeviceWroteTo(t *testing.T) {
	t.Parallel()
	stub, address := serveStub(t, accountprotocol.Version)
	catalogHash, shareHash := bytes.Repeat([]byte{7}, 32), bytes.Repeat([]byte{9}, 32)
	shareLog := append([]byte{0x02}, bytes.Repeat([]byte{4}, 16)...)
	stub.heads = []*accountv1.LogHead{{LogId: []byte{0x01}, Version: 12, Hash: catalogHash}, {LogId: shareLog, Version: 3, Hash: shareHash}}
	device := bytes.Repeat([]byte{5}, 32)

	heads, err := accountclient.NewAccountClient(address, http.DefaultClient, func() string { return "t" }).GetRevokeBoundaries(t.Context(), device)

	want := []accountclient.LogHead{{LogID: []byte{0x01}, Version: 12, Hash: catalogHash}, {LogID: shareLog, Version: 3, Hash: shareHash}}
	if err != nil || !reflect.DeepEqual(heads, want) {
		t.Errorf("heads = %+v, error = %v, want %+v", heads, err, want)
	}
	if len(stub.asked) != 1 || !bytes.Equal(stub.asked[0], device) {
		t.Errorf("the server was asked for %x, want the key of the device", stub.asked)
	}
}

func TestGetRevokeBoundariesOfADeviceThatWroteNothingIsEmpty(t *testing.T) {
	t.Parallel()
	_, address := serveStub(t, accountprotocol.Version)

	heads, err := accountclient.NewAccountClient(address, http.DefaultClient, func() string { return "t" }).GetRevokeBoundaries(t.Context(), bytes.Repeat([]byte{5}, 32))

	if err != nil || len(heads) != 0 {
		t.Errorf("heads = %+v, error = %v, want none", heads, err)
	}
}

func TestEndDeviceSessionsSendsTheKeyOfTheDevice(t *testing.T) {
	t.Parallel()
	stub, address := serveStub(t, accountprotocol.Version)
	device := bytes.Repeat([]byte{5}, 32)

	if err := accountclient.NewAccountClient(address, http.DefaultClient, func() string { return "t" }).EndDeviceSessions(t.Context(), device); err != nil {
		t.Fatal(err)
	}

	if len(stub.ended) != 1 || !bytes.Equal(stub.ended[0], device) {
		t.Errorf("the server ended the sessions of %x, want the key of the device", stub.ended)
	}
}

func TestEndDeviceSessionsReadsAnUnknownDeviceAndTheOwnDevice(t *testing.T) {
	t.Parallel()
	for code, want := range map[connect.Code]error{
		connect.CodeNotFound:         accountprotocol.ErrNoDevice,
		connect.CodeInvalidArgument:  accountprotocol.ErrOwnDevice,
		connect.CodePermissionDenied: accountprotocol.ErrWriteNotAllowed,
	} {
		stub, address := serveStub(t, accountprotocol.Version)
		stub.fail = connect.NewError(code, errors.New("refused"))

		err := accountclient.NewAccountClient(address, http.DefaultClient, func() string { return "t" }).EndDeviceSessions(t.Context(), bytes.Repeat([]byte{5}, 32))

		if !errors.Is(err, want) || connect.CodeOf(err) != code {
			t.Errorf("%v: error = %v, want %v with the Connect error kept", code, err, want)
		}
	}
}

func TestAnAccountCallAnsweredNotFoundIsNoDeviceOnlyForEndDeviceSessions(t *testing.T) {
	t.Parallel()
	stub, address := serveStub(t, accountprotocol.Version)
	stub.fail = connect.NewError(connect.CodeNotFound, errors.New("no"))

	_, err := accountclient.NewAccountClient(address, http.DefaultClient, func() string { return "t" }).GetRevokeBoundaries(t.Context(), bytes.Repeat([]byte{5}, 32))

	if errors.Is(err, accountprotocol.ErrNoDevice) || connect.CodeOf(err) != connect.CodeNotFound {
		t.Errorf("error = %v, want the Connect error NotFound as the server sent it", err)
	}
}

func TestGetAccountReadsNoBackupUntilMarkBackedUpRecordsIt(t *testing.T) {
	t.Parallel()
	_, address := serveStub(t, accountprotocol.Version)
	account := accountclient.NewAccountClient(address, http.DefaultClient, func() string { return "t" })

	before, err := account.GetAccount(t.Context())
	if err != nil || !before.BackedUpAt.IsZero() {
		t.Fatalf("before the backup: account = %+v, error = %v, want no backup", before, err)
	}
	marked, err := account.MarkBackedUp(t.Context())
	if err != nil || !marked.Equal(time.Unix(1_800_000_000, 0)) {
		t.Fatalf("MarkBackedUp = %v, %v, want the time of the record", marked, err)
	}
	after, err := account.GetAccount(t.Context())
	if err != nil || !after.BackedUpAt.Equal(marked) {
		t.Errorf("after the backup: account = %+v, error = %v, want backed up at %v", after, err, marked)
	}
}

func TestDeleteAccountSucceedsAndExportAccountReturnsTheDocument(t *testing.T) {
	t.Parallel()
	_, address := serveStub(t, accountprotocol.Version)
	account := accountclient.NewAccountClient(address, http.DefaultClient, func() string { return "token" })

	if err := account.DeleteAccount(t.Context(), bytes.Repeat([]byte{1}, 16), bytes.Repeat([]byte{8}, 64)); err != nil {
		t.Errorf("delete account: %v", err)
	}
	document, err := account.ExportAccount(t.Context())
	if err != nil || string(document) != `{"vaults":[]}` {
		t.Errorf("document = %q, error = %v, want the JSON of the server", document, err)
	}
}

func TestDeleteAccountFailsOnAnotherCodeThatNamesThePendingDeletion(t *testing.T) {
	t.Parallel()
	stub, address := serveStub(t, accountprotocol.Version)
	refusal := connect.NewError(connect.CodeInternal, errors.New("the account server failed"))
	refusal.Meta().Set(accountprotocol.HeaderDeletionState, "pending")
	stub.fail = refusal

	err := accountclient.NewAccountClient(address, http.DefaultClient, func() string { return "token" }).DeleteAccount(t.Context(), bytes.Repeat([]byte{1}, 16), bytes.Repeat([]byte{8}, 64))

	if connect.CodeOf(err) != connect.CodeInternal {
		t.Errorf("DeleteAccount of a failed server = %v, want the internal failure of the server", err)
	}
}

func TestACallToAServerThatIsNotThereIsUnreachable(t *testing.T) {
	t.Parallel()
	address := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	address.Close()
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()

	_, err := accountclient.NewAccountClient(address.URL, http.DefaultClient, func() string { return "t" }).GetAccountChain(ctx)

	if !errors.Is(err, accountprotocol.ErrUnreachable) {
		t.Errorf("error = %v, want ErrUnreachable", err)
	}
}

func TestACallOnABrokenConnectionIsUnreachable(t *testing.T) {
	t.Parallel()
	for _, cause := range []error{syscall.ECONNRESET, syscall.EPIPE} {
		t.Run(cause.Error(), func(t *testing.T) {
			networkFailure := &net.OpError{Op: "read", Net: "tcp", Source: nil, Addr: nil, Err: cause}
			client := &http.Client{Transport: failingTransport{err: networkFailure}}

			_, err := accountclient.NewAccountClient("http://127.0.0.1", client, func() string { return "t" }).GetAccountChain(t.Context())

			if !errors.Is(err, accountprotocol.ErrUnreachable) {
				t.Errorf("error = %v, want ErrUnreachable", err)
			}
		})
	}
}

func TestCanceledCallKeepsItsCancellation(t *testing.T) {
	t.Parallel()
	canceled := errors.Join(context.Canceled, syscall.ECONNRESET)
	client := &http.Client{Transport: failingTransport{err: canceled}}

	_, err := accountclient.NewAccountClient("http://127.0.0.1", client, func() string { return "t" }).GetAccountChain(t.Context())

	if !errors.Is(err, context.Canceled) || connect.CodeOf(err) != connect.CodeCanceled {
		t.Errorf("error = %v, want a canceled call", err)
	}
}

func TestCanceledExportKeepsItsCancellationWhenTheSocketBreaks(t *testing.T) {
	t.Parallel()
	for _, cause := range []error{syscall.ECONNRESET, syscall.EPIPE} {
		t.Run(cause.Error(), func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			networkFailure := &net.OpError{Op: "read", Net: "tcp", Source: nil, Addr: nil, Err: cause}
			body := failingBody{cancel: cancel, err: networkFailure}
			client := &http.Client{Transport: responseTransport{body: body, contentType: "application/connect+proto"}}

			_, err := accountclient.NewAccountClient("http://127.0.0.1", client, func() string { return "t" }).ExportAccount(ctx)

			if !errors.Is(err, context.Canceled) || !errors.Is(err, cause) || connect.CodeOf(err) != connect.CodeCanceled {
				t.Errorf("error = %v, want cancellation with the original socket failure", err)
			}
		})
	}
}

type failingBody struct {
	cancel context.CancelFunc
	err    error
}

func (r failingBody) Read([]byte) (int, error) {
	r.cancel()
	return 0, r.err
}

func (failingBody) Close() error { return nil }

type responseTransport struct {
	body        io.ReadCloser
	contentType string
}

func (r responseTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{
		StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {r.contentType}}, Body: r.body,
	}, nil
}

type failingTransport struct{ err error }

func (r failingTransport) RoundTrip(*http.Request) (*http.Response, error) { return nil, r.err }

type recordingTransport struct {
	mu      sync.Mutex
	headers []http.Header
}

func (r *recordingTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.headers = append(r.headers, request.Header.Clone())
	return nil, errors.New("no network in this test")
}

func TestAccountClientSendsNoBearerOverPlainHTTPToAnotherHost(t *testing.T) {
	t.Parallel()
	transport := &recordingTransport{}
	web := &http.Client{Transport: transport}

	if _, err := accountclient.NewAccountClient("http://account.example.org", web, func() string { return "token-of-the-session" }).GetAccountChain(t.Context()); err == nil {
		t.Error("the call over a transport with no network succeeded, want an error")
	}
	if _, err := accountclient.NewAccountClient("https://account.example.org", web, func() string { return "token-of-the-session" }).GetAccountChain(t.Context()); err == nil {
		t.Error("the call over a transport with no network succeeded, want an error")
	}

	if len(transport.headers) != 2 {
		t.Fatalf("the transport saw %d requests, want 2", len(transport.headers))
	}
	if got := transport.headers[0].Get("Authorization"); got != "" {
		t.Errorf("plain http sent Authorization = %q, want none", got)
	}
	if got := transport.headers[1].Get("Authorization"); got != "Bearer token-of-the-session" {
		t.Errorf("https sent Authorization = %q, want the bearer", got)
	}
}

func TestGetAccountChainByRootFindsNoAccountWhenTheCallFails(t *testing.T) {
	t.Parallel()
	stub, address := serveStub(t, accountprotocol.Version)
	stub.chain = []byte("chain-of-the-account")
	stub.fail = connect.NewError(connect.CodeUnauthenticated, errors.New("the signature does not verify"))

	account := accountclient.NewAccountClient(address, http.DefaultClient, func() string { return "" })
	answer, err := account.GetAccountChainByRoot(t.Context(), bytes.Repeat([]byte{1}, 16), bytes.Repeat([]byte{3}, 32), bytes.Repeat([]byte{8}, 64))

	if err == nil || answer.IsFound {
		t.Errorf("GetAccountChainByRoot = %+v, %v, want an error and no account", answer, err)
	}
}

func TestAppendChainReturnsTheChainTheServerStores(t *testing.T) {
	t.Parallel()
	_, address := serveStub(t, accountprotocol.Version)

	chain, err := accountclient.NewAccountClient(address, http.DefaultClient, func() string { return "token" }).AppendChain(t.Context(), []byte("chain-with-the-new-device"))

	if err != nil || string(chain) != "chain-with-the-new-device" {
		t.Errorf("AppendChain = %q, %v, want the stored chain", chain, err)
	}
}

func TestExportAccountFromAnAddressThatIsNoAddressFails(t *testing.T) {
	t.Parallel()
	if _, err := accountclient.NewAccountClient("::not an address", http.DefaultClient, func() string { return "token" }).ExportAccount(t.Context()); err == nil {
		t.Error("ExportAccount from no address succeeded, want an error")
	}
}

type closeFailingTransport struct {
	next http.RoundTripper
	err  error
}

func (r closeFailingTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	response, err := r.next.RoundTrip(request)
	if err != nil {
		return nil, err
	}
	response.Body = closeFailingBody{ReadCloser: response.Body, err: r.err}
	return response, nil
}

type closeFailingBody struct {
	io.ReadCloser
	err error
}

func (b closeFailingBody) Close() error {
	if err := b.ReadCloser.Close(); err != nil {
		return err
	}
	return b.err
}

func TestExportAccountFailsWhenTheConnectionFailsToClose(t *testing.T) {
	t.Parallel()
	_, address := serveStub(t, accountprotocol.Version)
	broken := &net.OpError{Op: "close", Net: "tcp", Err: syscall.ECONNRESET}
	web := &http.Client{Transport: closeFailingTransport{next: http.DefaultTransport, err: broken}}

	_, err := accountclient.NewAccountClient(address, web, func() string { return "token" }).ExportAccount(t.Context())

	if !errors.Is(err, syscall.ECONNRESET) {
		t.Errorf("ExportAccount = %v, want the failure of the close", err)
	}
}
