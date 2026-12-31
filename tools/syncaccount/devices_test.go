package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	accountv1 "github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1"
	"github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1/accountv1connect"
	"github.com/jiva-studio/numen/libs/shared/identity"
)

type syncServerStub struct {
	accountv1connect.UnimplementedSignInServiceHandler
	accountv1connect.UnimplementedAccountServiceHandler
	accountv1connect.UnimplementedSubscriptionServiceHandler

	mu       sync.Mutex
	audience string

	challengeErr error
	signInErr    error
	sessionToken string
	signIns      []*accountv1.SignInRequest

	chainReads []*accountv1.GetAccountChainByRootRequest
	issued     *accountv1.GetChallengeResponse

	chainByRoot    []byte
	chainByRootErr error

	appendChainErr error
	appendAuths    []string
	appendedChains [][]byte

	checkoutURL  string
	checkoutErr  error
	checkoutHits int

	subResponses      []subStep
	subCalls          int
	onGetSubscription func()
}

type subStep struct {
	resp *accountv1.GetSubscriptionResponse
	err  error
}

func (s *syncServerStub) GetChallenge(_ context.Context, _ *connect.Request[accountv1.GetChallengeRequest]) (*connect.Response[accountv1.GetChallengeResponse], error) {
	s.mu.Lock()
	err := s.challengeErr
	audience := s.audience
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}
	issued := &accountv1.GetChallengeResponse{
		ChallengeId: bytes.Repeat([]byte{0x11}, 16),
		Nonce:       bytes.Repeat([]byte{0x22}, 32),
		Audience:    audience,
		ExpiresAt:   newClock().Now().Add(time.Minute).Unix(),
	}
	s.mu.Lock()
	s.issued = issued
	s.mu.Unlock()
	return connect.NewResponse(issued), nil
}

func (s *syncServerStub) SignIn(_ context.Context, req *connect.Request[accountv1.SignInRequest]) (*connect.Response[accountv1.SignInResponse], error) {
	s.mu.Lock()
	s.signIns = append(s.signIns, req.Msg)
	err := s.signInErr
	token := s.sessionToken
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&accountv1.SignInResponse{
		SessionToken: token,
		ExpiresAt:    newClock().Now().Add(time.Hour).Unix(),
	}), nil
}

func (s *syncServerStub) GetAccountChainByRoot(_ context.Context, req *connect.Request[accountv1.GetAccountChainByRootRequest]) (*connect.Response[accountv1.GetAccountChainByRootResponse], error) {
	s.mu.Lock()
	s.chainReads = append(s.chainReads, req.Msg)
	err := s.chainByRootErr
	chain := s.chainByRoot
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&accountv1.GetAccountChainByRootResponse{Found: len(chain) > 0, Chain: chain}), nil
}

func (s *syncServerStub) AppendChain(_ context.Context, req *connect.Request[accountv1.AppendChainRequest]) (*connect.Response[accountv1.AppendChainResponse], error) {
	s.mu.Lock()
	s.appendAuths = append(s.appendAuths, req.Header().Get("Authorization"))
	s.appendedChains = append(s.appendedChains, append([]byte(nil), req.Msg.GetChain()...))
	err := s.appendChainErr
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&accountv1.AppendChainResponse{}), nil
}

func (s *syncServerStub) CreateCheckout(_ context.Context, _ *connect.Request[accountv1.CreateCheckoutRequest]) (*connect.Response[accountv1.CreateCheckoutResponse], error) {
	s.mu.Lock()
	s.checkoutHits++
	err := s.checkoutErr
	addr := s.checkoutURL
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&accountv1.CreateCheckoutResponse{CheckoutUrl: addr}), nil
}

func (s *syncServerStub) GetSubscription(_ context.Context, _ *connect.Request[accountv1.GetSubscriptionRequest]) (*connect.Response[accountv1.GetSubscriptionResponse], error) {
	s.mu.Lock()
	idx := s.subCalls
	s.subCalls++
	var step subStep
	if idx < len(s.subResponses) {
		step = s.subResponses[idx]
	} else if len(s.subResponses) > 0 {
		step = s.subResponses[len(s.subResponses)-1]
	}
	hook := s.onGetSubscription
	s.mu.Unlock()
	if hook != nil {
		hook()
	}
	if step.err != nil {
		return nil, step.err
	}
	if step.resp == nil {
		return connect.NewResponse(&accountv1.GetSubscriptionResponse{}), nil
	}
	return connect.NewResponse(step.resp), nil
}

func newSyncServerStub(t *testing.T) (*syncServerStub, string) {
	t.Helper()
	stub := &syncServerStub{sessionToken: "session-token-123"}
	server := httptest.NewServer(stub.getHandler())
	t.Cleanup(server.Close)
	stub.mu.Lock()
	stub.audience = server.URL
	stub.mu.Unlock()
	return stub, server.URL
}

func (stub *syncServerStub) getHandler() http.Handler {
	interceptor := connect.WithInterceptors(accountprotocol.NewVersionHandlerInterceptor(accountprotocol.Version))
	mux := http.NewServeMux()
	mux.Handle(accountv1connect.NewSignInServiceHandler(stub, interceptor))
	mux.Handle(accountv1connect.NewAccountServiceHandler(stub, interceptor))
	mux.Handle(accountv1connect.NewSubscriptionServiceHandler(stub, interceptor))
	return mux
}

func createTransport(handler http.Handler) roundTripFunc {
	return func(request *http.Request) (*http.Response, error) {
		if request.Body != nil {
			defer closeQuietly(request.Body)
		}
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		return recorder.Result(), nil
	}
}

func TestRunListDevices_ValidatesFlagsListsDevicesAndHandlesErrors(t *testing.T) {
	t.Parallel()
	stub, serverURL := newSyncServerStub(t)
	made, err := makeIdentity("devices-test", time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	wordsArg := strings.Join(made.words.List(), " ")

	var out bytes.Buffer
	if err := runListDevices(t.Context(), []string{"-unknown"}, &out); err == nil || !strings.Contains(err.Error(), "-unknown") {
		t.Errorf("runListDevices -unknown = %v, want -unknown error", err)
	}
	if err := runListDevices(t.Context(), []string{"-words", wordsArg}, &out); err == nil || !strings.Contains(err.Error(), "list-devices needs -sign-in-server and -words") {
		t.Errorf("runListDevices missing -sign-in-server = %v, want missing flags error", err)
	}
	if err := runListDevices(t.Context(), []string{"-sign-in-server", serverURL}, &out); err == nil || !strings.Contains(err.Error(), "list-devices needs -sign-in-server and -words") {
		t.Errorf("runListDevices missing -words = %v, want missing flags error", err)
	}
	if err := runListDevices(t.Context(), []string{"-sign-in-server", serverURL, "-words", "not valid words"}, &out); err == nil {
		t.Error("runListDevices with invalid words succeeded, want error")
	}

	stub.mu.Lock()
	stub.challengeErr = connect.NewError(connect.CodeUnavailable, errors.New("challenge down"))
	stub.mu.Unlock()
	if err := runListDevices(t.Context(), []string{"-sign-in-server", serverURL, "-words", wordsArg}, &out); err == nil {
		t.Error("runListDevices with challenge error succeeded, want error")
	}

	stub.mu.Lock()
	stub.challengeErr = nil
	stub.chainByRootErr = connect.NewError(connect.CodeInternal, errors.New("db down"))
	stub.mu.Unlock()
	if err := runListDevices(t.Context(), []string{"-sign-in-server", serverURL, "-words", wordsArg}, &out); err == nil {
		t.Error("runListDevices with chainByRoot error succeeded, want error")
	}

	stub.mu.Lock()
	stub.chainByRootErr = nil
	stub.chainByRoot = nil
	stub.mu.Unlock()
	out.Reset()
	if err := runListDevices(t.Context(), []string{"-sign-in-server", serverURL, "-words", wordsArg}, &out); err != nil {
		t.Fatalf("runListDevices not found = %v, want nil", err)
	}
	if got := strings.TrimSpace(out.String()); got != "[]" {
		t.Errorf("runListDevices not found output = %q, want []", got)
	}

	stub.mu.Lock()
	stub.chainByRootErr = nil
	stub.chainByRoot = []byte("corrupt-chain")
	stub.mu.Unlock()
	err = runListDevices(t.Context(), []string{"-sign-in-server", serverURL, "-words", wordsArg}, &out)
	if err == nil || !strings.Contains(err.Error(), "read the chain the server holds") || errors.Unwrap(err) == nil {
		t.Errorf("runListDevices corrupt chain = %v, want wrapped parse error", err)
	}

	stub.mu.Lock()
	stub.chainByRoot = made.chain.Bytes()
	stub.mu.Unlock()
	out.Reset()
	if err := runListDevices(t.Context(), []string{"-sign-in-server", serverURL, "-words", wordsArg}, &out); err != nil {
		t.Fatalf("runListDevices valid = %v, want nil", err)
	}
	var got []string
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("unmarshal fingerprints: %v", err)
	}
	var want []string
	for _, d := range made.chain.GetRoster().ListActive() {
		want = append(want, d.Public.Fingerprint().String())
	}
	if !slices.Equal(got, want) {
		t.Errorf("fingerprints = %v, want %v", got, want)
	}

	writeErr := errors.New("stdout broken")
	if err := runListDevices(t.Context(), []string{"-sign-in-server", serverURL, "-words", wordsArg}, errWriter{err: writeErr}); !errors.Is(err, writeErr) {
		t.Errorf("runListDevices failing writer = %v, want %v", err, writeErr)
	}

	root, err := made.words.DeriveRecoveryKey()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := identity.ParseChain(made.chain.Bytes()); err != nil {
		t.Fatal(err)
	}
	stub.mu.Lock()
	stub.chainByRootErr = nil
	stub.chainByRoot = nil
	stub.mu.Unlock()
	empty, err := readDevices(t.Context(), serverURL, root)
	if err != nil || empty == nil || len(empty) != 0 {
		t.Errorf("readDevices not found = (%#v, %v), want ([]string{}, nil)", empty, err)
	}
}

func TestListDevicesReadsTheChainWithTheRecoveryKeySignedForNumenAccount(t *testing.T) {
	t.Parallel()
	stub, serverURL := newSyncServerStub(t)
	made, err := makeIdentity("devices of numen account", newClock().Now())
	if err != nil {
		t.Fatal(err)
	}
	root, err := made.words.DeriveRecoveryKey()
	if err != nil {
		t.Fatal(err)
	}

	if _, err := readDevices(t.Context(), serverURL, root); err != nil {
		t.Fatal(err)
	}

	stub.mu.Lock()
	defer stub.mu.Unlock()
	read := stub.chainReads[0]
	message := accountprotocol.GetChainReadMessage(stub.issued, read.GetRootSignKey(), accountprotocol.Version)
	if !identity.VerifyForRecovery(read.GetRootSignKey(), accountprotocol.AccountPluginID, message, [64]byte(read.GetSignature())) {
		t.Error("the chain read is not signed for Numen Account")
	}
}

func TestSeedSignsInAsNumenAccount(t *testing.T) {
	t.Parallel()
	stub, serverURL := newSyncServerStub(t)
	var out bytes.Buffer

	if err := runSeed(t.Context(), []string{"-label", "seed of numen account", "-sign-in-server", serverURL, "-out", t.TempDir()}, &out); err != nil {
		t.Fatal(err)
	}

	stub.mu.Lock()
	defer stub.mu.Unlock()
	signIn := stub.signIns[0]
	message := accountprotocol.GetSignInMessage(stub.issued, signIn.GetDeviceSignKey(), accountprotocol.Version)
	if !identity.VerifyForPlugin(signIn.GetDeviceSignKey(), accountprotocol.AccountPluginID, message, [64]byte(signIn.GetSignature())) {
		t.Error("the sign-in is not signed for Numen Account")
	}
}
