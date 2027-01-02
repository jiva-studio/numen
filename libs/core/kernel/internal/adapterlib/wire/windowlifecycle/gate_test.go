package windowlifecycle

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/logs"
	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

type fixedClock struct{}

func (fixedClock) Now() time.Time { return time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC) }

const harborPhrase = "open sesame for the harbor"

func recordCreateProviderConnection(t *testing.T, wantFailure bool, serve func() error) []logs.Entry {
	t.Helper()
	var gate Gate
	var mu sync.Mutex
	var entries []logs.Entry
	gate.SetCallTrace(fixedClock{}, func(entry logs.Entry) {
		mu.Lock()
		defer mu.Unlock()
		entries = append(entries, entry)
	})
	handler := connect.NewUnaryHandler(
		numenv1connect.ProviderConnectionServiceCreateProviderConnectionProcedure,
		func(context.Context, *connect.Request[v1.CreateProviderConnectionRequest]) (*connect.Response[v1.CreateProviderConnectionResponse], error) {
			if err := serve(); err != nil {
				return nil, err
			}
			return connect.NewResponse(&v1.CreateProviderConnectionResponse{}), nil
		},
		gate.CountQuestions(),
	)
	mux := http.NewServeMux()
	mux.Handle(numenv1connect.ProviderConnectionServiceCreateProviderConnectionProcedure, handler)
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	client := numenv1connect.NewProviderConnectionServiceClient(server.Client(), server.URL)
	_, err := client.CreateProviderConnection(t.Context(), connect.NewRequest(&v1.CreateProviderConnectionRequest{
		TypeId:  "harbor",
		Name:    "Harbor",
		Secrets: map[string]string{"apiKey": harborPhrase},
	}))
	if (err != nil) != wantFailure {
		t.Fatalf("call error = %v, want failure %v", err, wantFailure)
	}
	mu.Lock()
	defer mu.Unlock()
	return entries
}

func assertNoSecret(t *testing.T, entries []logs.Entry) {
	t.Helper()
	if len(entries) != 1 {
		t.Fatalf("recorded %d entries, want 1", len(entries))
	}
	entry := entries[0]
	if strings.Contains(entry.Message, harborPhrase) {
		t.Errorf("message holds the secret: %q", entry.Message)
	}
	for key, value := range entry.Properties {
		if strings.Contains(value, harborPhrase) {
			t.Errorf("property %s holds the secret: %q", key, value)
		}
	}
	for _, key := range []string{"request", "response"} {
		if _, found := entry.Properties[key]; found {
			t.Errorf("property %s is recorded, want no body", key)
		}
	}
}

func TestCallTraceOfSuccessfulCallRecordsNoSecret(t *testing.T) {
	entries := recordCreateProviderConnection(t, false, func() error { return nil })
	assertNoSecret(t, entries)
	if got := entries[0].Properties["method"]; got != `"CreateProviderConnection"` {
		t.Errorf("method = %s, want the method name", got)
	}
}

func TestCallTraceOfFailedCallRecordsNoSecretAndErrorCode(t *testing.T) {
	entries := recordCreateProviderConnection(t, true, func() error {
		return connect.NewError(connect.CodeInvalidArgument, errors.New("rejected key "+harborPhrase))
	})
	assertNoSecret(t, entries)
	if entries[0].Level != logs.LevelError {
		t.Errorf("level = %v, want error", entries[0].Level)
	}
	if got := entries[0].Properties["error"]; got != `"invalid_argument"` {
		t.Errorf("error = %s, want the error code", got)
	}
}

func serveWatchEdits(t *testing.T, gate *Gate, serve func(ctx context.Context) error) numenv1connect.NoteServiceClient {
	t.Helper()
	handler := connect.NewServerStreamHandler(
		numenv1connect.NoteServiceWatchEditsProcedure,
		func(ctx context.Context, _ *connect.Request[v1.WatchEditsRequest], out *connect.ServerStream[v1.WatchEditsResponse]) error {
			if err := out.Send(&v1.WatchEditsResponse{}); err != nil {
				return err
			}
			return serve(ctx)
		},
		gate.CountQuestions(),
	)
	mux := http.NewServeMux()
	mux.Handle(numenv1connect.NoteServiceWatchEditsProcedure, handler)
	server := httptest.NewUnstartedServer(mux)
	server.EnableHTTP2 = true
	server.StartTLS()
	t.Cleanup(server.Close)
	return numenv1connect.NewNoteServiceClient(server.Client(), server.URL)
}

func TestCloseEndsAnOpenStreamBeforeItReturns(t *testing.T) {
	var gate Gate
	ended := make(chan struct{})
	client := serveWatchEdits(t, &gate, func(ctx context.Context) error {
		<-ctx.Done()
		close(ended)
		return nil
	})
	stream, err := client.WatchEdits(t.Context(), connect.NewRequest(&v1.WatchEditsRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	if !stream.Receive() {
		t.Fatalf("the stream did not open: %v", stream.Err())
	}

	gate.Close()

	select {
	case <-ended:
	default:
		t.Fatal("Close returned while the stream was still running")
	}
}

func TestAStreamOpenedAfterCloseIsRefused(t *testing.T) {
	var gate Gate
	client := serveWatchEdits(t, &gate, func(ctx context.Context) error {
		<-ctx.Done()
		return nil
	})
	gate.Close()

	stream, err := client.WatchEdits(t.Context(), connect.NewRequest(&v1.WatchEditsRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	for stream.Receive() {
	}
	if got := connect.CodeOf(stream.Err()); got != connect.CodeUnavailable {
		t.Fatalf("code = %v, want %v", got, connect.CodeUnavailable)
	}
}

func answerWithFailure(t *testing.T, procedure string, failure error) []logs.Entry {
	t.Helper()
	var gate Gate
	var entries []logs.Entry
	gate.SetCallTrace(fixedClock{}, func(entry logs.Entry) { entries = append(entries, entry) })
	if err := gate.answer(t.Context(), procedure, func(context.Context) error { return failure }); err == nil {
		t.Fatal("the call did not fail")
	}
	return entries
}

func TestCallTraceOfInternalIdentityFailureRecordsTheErrorText(t *testing.T) {
	failure := connect.NewError(connect.CodeInternal, errors.New("the key store failed: read the identity"))
	entries := answerWithFailure(t, "/numen.v1.IdentityService/GetIdentity", failure)
	if got := entries[0].Properties["detail"]; got != `"internal: the key store failed: read the identity"` {
		t.Errorf("detail = %s, want the error text", got)
	}
}

func TestCallTraceOfAFailureWithAReasonRecordsTheErrorText(t *testing.T) {
	failure := connect.NewError(connect.CodeFailedPrecondition, errors.New("no vault is open"))
	entries := answerWithFailure(t, numenv1connect.FileServiceFetchFileProcedure, failure)
	if got := entries[0].Properties["detail"]; got != `"failed_precondition: no vault is open"` {
		t.Errorf("detail = %s, want the error text", got)
	}
}

func recordRefusal(procedure string, response connect.AnyResponse) []logs.Entry {
	var gate Gate
	var entries []logs.Entry
	gate.SetCallTrace(fixedClock{}, func(entry logs.Entry) { entries = append(entries, entry) })
	gate.recordRefusal(procedure, response)
	return entries
}

func TestCallTraceOfAnAnsweredErrorCodeRecordsItsDetail(t *testing.T) {
	entries := recordRefusal(numenv1connect.FileServiceFetchFileProcedure, connect.NewResponse(&v1.FetchFileResponse{
		Error: v1.ErrorCode_ERROR_CODE_UNAVAILABLE, Detail: "the server is offline",
	}))
	if len(entries) != 1 || entries[0].Properties["detail"] != `"the server is offline"` {
		t.Errorf("entries = %v, want one with the detail", entries)
	}
}

func TestCallTraceOfACompletedCallRecordsNoDetail(t *testing.T) {
	for _, response := range []connect.AnyResponse{
		connect.NewResponse(&v1.FetchFileResponse{}),
		connect.NewResponse(&v1.FetchFileResponse{Detail: "only a notice"}),
		connect.NewResponse(&v1.FetchFileResponse{Error: v1.ErrorCode_ERROR_CODE_INVALID}),
		connect.NewResponse(&v1.ReportTaskResponse{}),
	} {
		if entries := recordRefusal(numenv1connect.FileServiceFetchFileProcedure, response); len(entries) != 0 {
			t.Errorf("entries = %v, want none", entries)
		}
	}
}

func TestCallTraceLimitsTheDetailInRunes(t *testing.T) {
	for _, count := range []int{399, 400, 401} {
		entries := recordRefusal(numenv1connect.FileServiceFetchFileProcedure, connect.NewResponse(&v1.FetchFileResponse{
			Error: v1.ErrorCode_ERROR_CODE_UNAVAILABLE, Detail: strings.Repeat("é", count),
		}))
		want := "\"" + strings.Repeat("é", min(count, 400)) + "\""
		if len(entries) != 1 || entries[0].Properties["detail"] != want {
			t.Errorf("detail of %d runes: %v, want %s", count, entries, want)
		}
	}
}

func TestCallTraceRecordsCallerDurationAndLevel(t *testing.T) {
	start := fixedClock{}.Now()
	for _, c := range []struct {
		procedure string
		caller    plugindomain.Caller
		want      string
		level     logs.Level
	}{
		{"/numen.v1.NoteService/CreateNote", plugindomain.Caller{PluginID: "atlas"}, "NoteService/CreateNote [atlas]", logs.LevelInfo},
		{"/NoteService/ChooseNote", plugindomain.Caller{Who: plugindomain.WhoWindow}, "NoteService/ChooseNote [Window]", logs.LevelInfo},
		{"/WindowService/WriteOpenTabs", plugindomain.Caller{}, "WindowService/WriteOpenTabs", logs.LevelDebug},
		{"/WindowService/WriteTabLinks", plugindomain.Caller{}, "WindowService/WriteTabLinks", logs.LevelDebug},
		{"/NoteService/GetNote", plugindomain.Caller{}, "NoteService/GetNote", logs.LevelDebug},
	} {
		var entry logs.Entry
		trace := callTrace{clock: fixedClock{}, record: func(got logs.Entry) { entry = got }}
		ctx := plugindomain.WithCaller(t.Context(), c.caller)
		trace.recordCall(ctx, start.Add(-1250*time.Microsecond), c.procedure, nil)
		if entry.Level != c.level || entry.Message != "RPC: "+c.want+" (1.25 ms)" || entry.Properties["durationMs"] != "1.25" {
			t.Errorf("trace of %s = %+v, want level %v and %s in 1.25 ms", c.procedure, entry, c.level, c.want)
		}
		if c.caller.PluginID != "" && entry.Properties["caller"] != `"atlas"` {
			t.Errorf("caller = %q, want atlas", entry.Properties["caller"])
		}
	}
}

func TestTheGateAnswersWithoutATraceForLogCallsAndIncompleteTraces(t *testing.T) {
	for _, trace := range []*callTrace{
		nil,
		{clock: fixedClock{}},
		{record: func(logs.Entry) { t.Error("recorded without a clock") }},
	} {
		var gate Gate
		gate.trace.Store(trace)
		if err := gate.answer(t.Context(), "/NoteService/GetNote", func(context.Context) error { return nil }); err != nil {
			t.Fatal(err)
		}
		gate.recordRefusal("/NoteService/GetNote", connect.NewResponse(&v1.FetchFileResponse{
			Error: v1.ErrorCode_ERROR_CODE_INVALID, Detail: "invalid",
		}))
	}
	var gate Gate
	gate.SetCallTrace(fixedClock{}, func(logs.Entry) { t.Error("recorded a log call") })
	if err := gate.answer(t.Context(), "/numen.v1.LogService/WatchLogs", func(context.Context) error { return nil }); err != nil {
		t.Fatal(err)
	}
	gate.Close()
	if !gate.IsClosed() || gate.BeginQuestion() {
		t.Error("the closed gate accepted a question")
	}
	if err := gate.answer(t.Context(), "/NoteService/GetNote", func(context.Context) error {
		t.Fatal("served a call after closing")
		return nil
	}); !errors.Is(err, ErrShut) {
		t.Errorf("error = %v, want ErrShut", err)
	}
}

func TestCallTraceOfAnAnsweredErrorCodeOfAServiceWithSecretsRecordsNoDetail(t *testing.T) {
	entries := recordRefusal(
		numenv1connect.ProviderConnectionServiceCreateProviderConnectionProcedure,
		connect.NewResponse(&v1.CreateProviderConnectionResponse{
			Error: v1.ErrorCode_ERROR_CODE_INVALID, Detail: "rejected key " + harborPhrase,
		}),
	)
	if len(entries) != 0 {
		t.Errorf("entries = %v, want none", entries)
	}
}

func TestCallTraceOfInternalFailureOfAnotherServiceRecordsNoErrorText(t *testing.T) {
	failure := connect.NewError(connect.CodeInternal, errors.New("rejected key "+harborPhrase))
	entries := answerWithFailure(t, numenv1connect.ProviderConnectionServiceCreateProviderConnectionProcedure, failure)
	assertNoSecret(t, entries)
	if _, found := entries[0].Properties["detail"]; found {
		t.Error("a detail is recorded, want none")
	}
}
