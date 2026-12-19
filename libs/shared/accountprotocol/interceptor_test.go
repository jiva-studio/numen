package accountprotocol_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"syscall"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/dynamicpb"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	accountv1 "github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1"
	"github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1/accountv1connect"
)

type recordingService struct {
	accountv1connect.UnimplementedSignInServiceHandler

	mu      sync.Mutex
	headers []string
}

func (s *recordingService) GetChallenge(_ context.Context, req *connect.Request[accountv1.GetChallengeRequest]) (*connect.Response[accountv1.GetChallengeResponse], error) {
	s.mu.Lock()
	s.headers = append(s.headers, req.Header().Get(accountprotocol.HeaderVersion))
	s.mu.Unlock()
	return connect.NewResponse(newChallenge()), nil
}

func (s *recordingService) calls() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.headers...)
}

func serve(t *testing.T, serverVersion uint32) (*recordingService, string) {
	t.Helper()
	service := &recordingService{}
	mux := http.NewServeMux()
	mux.Handle(accountv1connect.NewSignInServiceHandler(service, connect.WithInterceptors(accountprotocol.NewVersionHandlerInterceptor(serverVersion))))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return service, server.URL
}

func ask(url string, options ...connect.ClientOption) error {
	client := accountv1connect.NewSignInServiceClient(http.DefaultClient, url, options...)
	_, err := client.GetChallenge(context.Background(), connect.NewRequest(&accountv1.GetChallengeRequest{DeviceSignKey: make([]byte, 32)}))
	return err
}

func TestAClientSendsTheProtocolVersionOfItsPackageInTheHeaderOfEveryRequest(t *testing.T) {
	service, url := serve(t, accountprotocol.Version)

	if err := ask(url, connect.WithInterceptors(accountprotocol.NewVersionInterceptor())); err != nil {
		t.Fatal(err)
	}

	if got := service.calls(); len(got) != 1 || got[0] != "2" {
		t.Errorf("headers the service saw = %q, want [2]", got)
	}
}

func TestAServerOfAnotherVersionAnswersFailedPreconditionAndNeverRunsTheCall(t *testing.T) {
	service, url := serve(t, accountprotocol.Version+1)

	err := ask(url, connect.WithInterceptors(accountprotocol.NewVersionInterceptor()))

	if !errors.Is(err, accountprotocol.ErrUpdateRequired) {
		t.Fatalf("error = %v, want ErrUpdateRequired", err)
	}
	if connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Errorf("code = %v, want failed precondition", connect.CodeOf(err))
	}
	if got := service.calls(); len(got) != 0 {
		t.Errorf("the service ran %d calls, want none", len(got))
	}
	failure, ok := errors.AsType[*connect.Error](err)
	if !ok || len(failure.Details()) == 0 {
		t.Fatalf("error = %v, want preserved UpdateRequired detail", err)
	}
}

func TestTheMismatchCarriesTheVersionOfTheServerInAnUpdateRequiredDetail(t *testing.T) {
	_, url := serve(t, 7)

	err := ask(url)

	var failure *connect.Error
	if !errors.As(err, &failure) || failure.Code() != connect.CodeFailedPrecondition {
		t.Fatalf("error = %v, want a failed precondition", err)
	}
	var required *accountv1.UpdateRequired
	for _, detail := range failure.Details() {
		if value, valueErr := detail.Value(); valueErr == nil {
			if one, isRequired := value.(*accountv1.UpdateRequired); isRequired {
				required = one
			}
		}
	}
	if required == nil || required.GetServerVersion() != 7 {
		t.Errorf("detail = %v, want UpdateRequired with server version 7", required)
	}
}

func TestARequestWithoutTheHeaderOrWithAHeaderThatIsNoNumberIsAMismatch(t *testing.T) {
	service, url := serve(t, accountprotocol.Version)
	notANumber := connect.WithInterceptors(connect.UnaryInterceptorFunc(func(next connect.UnaryFunc) connect.UnaryFunc {
		return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
			req.Header().Set(accountprotocol.HeaderVersion, "one")
			return next(ctx, req)
		}
	}))

	for name, option := range map[string]connect.ClientOption{"no header": connect.WithInterceptors(), "not a number": notANumber} {
		err := ask(url, option)
		if connect.CodeOf(err) != connect.CodeFailedPrecondition {
			t.Errorf("%s: error = %v, want failed precondition", name, err)
		}
	}
	if got := service.calls(); len(got) != 0 {
		t.Errorf("the service ran %d calls, want none", len(got))
	}
}

func TestAnErrorThatIsNotAMismatchIsLeftAsTheServerSentIt(t *testing.T) {
	_, url := serve(t, accountprotocol.Version)
	client := accountv1connect.NewSignInServiceClient(http.DefaultClient, url, connect.WithInterceptors(accountprotocol.NewVersionInterceptor()))

	_, err := client.SignIn(t.Context(), connect.NewRequest(&accountv1.SignInRequest{}))

	if errors.Is(err, accountprotocol.ErrUpdateRequired) || connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Errorf("error = %v, want the unimplemented of the service", err)
	}
}

type stubStreamingClientConn struct {
	connect.StreamingClientConn
	header       http.Header
	receiveErr   error
	closeRespErr error
}

func (s *stubStreamingClientConn) RequestHeader() http.Header { return s.header }
func (s *stubStreamingClientConn) Receive(any) error          { return s.receiveErr }
func (s *stubStreamingClientConn) CloseResponse() error       { return s.closeRespErr }

type stubStreamingHandlerConn struct {
	connect.StreamingHandlerConn
	header http.Header
}

func (s *stubStreamingHandlerConn) RequestHeader() http.Header { return s.header }

func newUnknownErrorDetail(t *testing.T) *connect.ErrorDetail {
	t.Helper()
	fileName := "unknown_detail_test.proto"
	msgName := "UnknownDetail"
	fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name:        &fileName,
		MessageType: []*descriptorpb.DescriptorProto{{Name: &msgName}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	detail, err := connect.NewErrorDetail(dynamicpb.NewMessage(fd.Messages().Get(0)))
	if err != nil {
		t.Fatal(err)
	}
	return detail
}

func newUpdateRequiredError(t *testing.T, code connect.Code, extra ...*connect.ErrorDetail) *connect.Error {
	t.Helper()
	failure := connect.NewError(code, errors.New("mismatch"))
	for _, d := range extra {
		failure.AddDetail(d)
	}
	detail, err := connect.NewErrorDetail(&accountv1.UpdateRequired{ServerVersion: 9})
	if err != nil {
		t.Fatal(err)
	}
	failure.AddDetail(detail)
	return failure
}

func TestVersionInterceptor_StreamingClientSetsHeaderAndMapsErrors(t *testing.T) {
	t.Parallel()
	interceptor := accountprotocol.NewVersionInterceptor()
	mismatch := newUpdateRequiredError(t, connect.CodeFailedPrecondition)

	stub := &stubStreamingClientConn{
		header:       make(http.Header),
		receiveErr:   mismatch,
		closeRespErr: mismatch,
	}
	wrapped := interceptor.WrapStreamingClient(func(context.Context, connect.Spec) connect.StreamingClientConn {
		return stub
	})
	conn := wrapped(t.Context(), connect.Spec{})
	if got := stub.header.Get(accountprotocol.HeaderVersion); got != "2" {
		t.Errorf("stream header = %q, want 2", got)
	}
	if err := conn.Receive(nil); !errors.Is(err, accountprotocol.ErrUpdateRequired) {
		t.Errorf("Receive error = %v, want ErrUpdateRequired", err)
	}
	if err := conn.CloseResponse(); !errors.Is(err, accountprotocol.ErrUpdateRequired) {
		t.Errorf("CloseResponse error = %v, want ErrUpdateRequired", err)
	}

	called := false
	handler := interceptor.WrapStreamingHandler(func(context.Context, connect.StreamingHandlerConn) error {
		called = true
		return nil
	})
	if err := handler(t.Context(), &stubStreamingHandlerConn{header: make(http.Header)}); err != nil || !called {
		t.Errorf("client WrapStreamingHandler err=%v called=%v, want nil and true", err, called)
	}
}

func TestVersionInterceptor_MapsCanceledSocketAndUpdateDetails(t *testing.T) {
	t.Parallel()
	interceptor := accountprotocol.NewVersionInterceptor()
	invoke := func(ctx context.Context, nextErr error) error {
		fn := interceptor.WrapUnary(func(context.Context, connect.AnyRequest) (connect.AnyResponse, error) {
			return nil, nextErr
		})
		_, err := fn(ctx, connect.NewRequest(&accountv1.GetChallengeRequest{}))
		return err
	}

	canceledCtx, cancel := context.WithCancel(t.Context())
	cancel()

	sockErr := connect.NewError(connect.CodeCanceled, syscall.ECONNRESET)
	if err := invoke(canceledCtx, sockErr); !errors.Is(err, context.Canceled) || !errors.Is(err, syscall.ECONNRESET) {
		t.Errorf("canceled socket error = %v, want both context.Canceled and ECONNRESET", err)
	}
	if err := invoke(t.Context(), sockErr); errors.Is(err, context.Canceled) {
		t.Errorf("active context socket error = %v, must not wrap context.Canceled", err)
	}
	otherErr := connect.NewError(connect.CodeUnavailable, errors.New("down"))
	if err := invoke(canceledCtx, otherErr); errors.Is(err, context.Canceled) {
		t.Errorf("canceled non-socket error = %v, must not wrap context.Canceled", err)
	}

	wrongCode := newUpdateRequiredError(t, connect.CodeInvalidArgument)
	if err := invoke(t.Context(), wrongCode); errors.Is(err, accountprotocol.ErrUpdateRequired) {
		t.Errorf("wrong code with UpdateRequired detail = %v, must not wrap ErrUpdateRequired", err)
	}

	withUnknownFirst := newUpdateRequiredError(t, connect.CodeFailedPrecondition, newUnknownErrorDetail(t))
	if err := invoke(t.Context(), withUnknownFirst); !errors.Is(err, accountprotocol.ErrUpdateRequired) {
		t.Errorf("unknown detail before UpdateRequired = %v, want ErrUpdateRequired", err)
	}

	plainPrecond := connect.NewError(connect.CodeFailedPrecondition, errors.New("other precondition"))
	if err := invoke(t.Context(), plainPrecond); err == nil || errors.Is(err, accountprotocol.ErrUpdateRequired) || connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Errorf("plain precondition = %v, want original CodeFailedPrecondition", err)
	}
}

func TestVersionHandlerInterceptor_StreamingAndVersionParsingBounds(t *testing.T) {
	t.Parallel()
	interceptor := accountprotocol.NewVersionHandlerInterceptor(10)

	clientCalled := false
	clientFn := interceptor.WrapStreamingClient(func(context.Context, connect.Spec) connect.StreamingClientConn {
		clientCalled = true
		return &stubStreamingClientConn{header: make(http.Header)}
	})
	_ = clientFn(t.Context(), connect.Spec{})
	if !clientCalled {
		t.Error("handler WrapStreamingClient did not invoke next")
	}

	sentinel := errors.New("stream failed")
	handlerCalled := false
	streamHandler := interceptor.WrapStreamingHandler(func(context.Context, connect.StreamingHandlerConn) error {
		handlerCalled = true
		return sentinel
	})

	badConn := &stubStreamingHandlerConn{header: http.Header{accountprotocol.HeaderVersion: {"9"}}}
	if err := streamHandler(t.Context(), badConn); connect.CodeOf(err) != connect.CodeFailedPrecondition || handlerCalled {
		t.Errorf("wrong stream version: err=%v called=%v, want CodeFailedPrecondition and false", err, handlerCalled)
	}

	goodConn := &stubStreamingHandlerConn{header: http.Header{accountprotocol.HeaderVersion: {"10"}}}
	if err := streamHandler(t.Context(), goodConn); !errors.Is(err, sentinel) || !handlerCalled {
		t.Errorf("matching stream version: err=%v called=%v, want sentinel and true", err, handlerCalled)
	}

	checkHeader := func(serverVersion uint32, header string) error {
		h := accountprotocol.NewVersionHandlerInterceptor(serverVersion).WrapStreamingHandler(
			func(context.Context, connect.StreamingHandlerConn) error { return nil },
		)
		return h(t.Context(), &stubStreamingHandlerConn{header: http.Header{accountprotocol.HeaderVersion: {header}}})
	}
	if err := checkHeader(1<<31, "2147483648"); err != nil {
		t.Errorf("version 1<<31 rejected: %v", err)
	}
	if err := checkHeader(0, "4294967296"); connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Errorf("overflow 1<<32 for version 0: err = %v, want CodeFailedPrecondition", err)
	}
	if err := checkHeader(0, "not-a-number"); connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Errorf("non-numeric header for version 0: err = %v, want CodeFailedPrecondition", err)
	}
}
