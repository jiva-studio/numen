package connectioncall_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/connection"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/modelcall"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/connectioncall"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/searchcancel"
)

type fakeCalls struct {
	mu      sync.Mutex
	frames  []string
	done    string
	err     error
	plugin  string
	request modelcall.Request
	started chan struct{}
}

func (f *fakeCalls) Call(ctx context.Context, pluginID string, request modelcall.Request, send modelcall.Send) ([]byte, error) {
	f.mu.Lock()
	f.plugin, f.request = pluginID, request
	started := f.started
	f.mu.Unlock()
	for _, one := range f.frames {
		if err := send([]byte(one)); err != nil {
			return nil, err
		}
	}
	if started != nil {
		close(started)
		<-ctx.Done()
		return nil, ctx.Err()
	}
	if f.err != nil {
		return nil, f.err
	}
	return []byte(f.done), nil
}

type fakeRows struct {
	plugin       string
	operation    string
	connectionID string
	field        string
	options      map[string]string
	listErr      error
}

func (f *fakeRows) ListRows(pluginID, operation string) ([]modelcall.Row, error) {
	f.plugin, f.operation = pluginID, operation
	if f.listErr != nil {
		return nil, f.listErr
	}
	return []modelcall.Row{{
		ConnectionID: "c-claude", ConnectionName: "Claude", Options: map[string]string{"model": "opus"},
		Fields: []modelcall.RowField{{Key: "model", Title: "Model", OptionsFrom: "llm.models", IsRequired: true}},
	}}, nil
}

func (f *fakeRows) ListRowOptions(
	_ context.Context, pluginID, operation, connectionID, field string, options map[string]string,
) ([]modelcall.Option, error) {
	f.plugin, f.operation, f.connectionID, f.field, f.options = pluginID, operation, connectionID, field, options
	if connectionID != "c-claude" || field != "reasoning" || options["model"] != "opus" {
		return nil, connection.ErrNotFound
	}
	return []modelcall.Option{{Value: "high", Title: "High", Group: "Effort"}}, nil
}

func passThroughIdentify(ctx context.Context, _ http.Header, requested string) (context.Context, string, error) {
	return ctx, requested, nil
}

func createClient(
	t *testing.T,
	calls connectioncall.Calls,
	rows connectioncall.Rows,
	identify connectioncall.Identify,
) numenv1connect.ConnectionCallServiceClient {
	t.Helper()
	if identify == nil {
		identify = passThroughIdentify
	}
	handler := connectioncall.NewHandler(
		func() connectioncall.Calls { return calls },
		func() connectioncall.Rows { return rows },
		identify,
		searchcancel.NewSearches(testsupport.GetMachine()),
	)
	mux := http.NewServeMux()
	mux.Handle(numenv1connect.NewConnectionCallServiceHandler(handler))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return numenv1connect.NewConnectionCallServiceClient(server.Client(), server.URL)
}

type callOutcome struct {
	frames  []string
	done    string
	isDone  bool
	failure *v1.CallFailure
}

func invokeCall(
	t *testing.T,
	client numenv1connect.ConnectionCallServiceClient,
	request *connect.Request[v1.ConnectionCallServiceCallRequest],
) (got callOutcome, err error) {
	t.Helper()
	stream, err := client.Call(t.Context(), request)
	if err != nil {
		return callOutcome{}, err
	}
	defer func() { err = errors.Join(err, stream.Close()) }()
	for stream.Receive() {
		switch frame := stream.Msg().GetFrame().(type) {
		case *v1.ConnectionCallServiceCallResponse_Data:
			got.frames = append(got.frames, string(frame.Data))
		case *v1.ConnectionCallServiceCallResponse_Done:
			got.done, got.isDone = string(frame.Done), true
		case *v1.ConnectionCallServiceCallResponse_Failure:
			got.failure = frame.Failure
		}
	}
	return got, stream.Err()
}

func TestCallStreamsFramesAndFinalPayload(t *testing.T) {
	calls := &fakeCalls{frames: []string{"Front: ", "the capital"}, done: "finish"}
	client := createClient(t, calls, nil, nil)

	got, err := invokeCall(t, client, connect.NewRequest(&v1.ConnectionCallServiceCallRequest{
		PluginId: "md.numen.views.flashcards", Operation: "llm.chat",
		Payload: []byte("make a card"), Priority: v1.Priority_PRIORITY_INTERACTIVE,
	}))

	if err != nil || !slices.Equal(got.frames, []string{"Front: ", "the capital"}) || !got.isDone || got.done != "finish" || got.failure != nil {
		t.Fatalf("Call = %+v, %v", got, err)
	}
	if calls.plugin != "md.numen.views.flashcards" || calls.request.Operation != "llm.chat" ||
		string(calls.request.Payload) != "make a card" || calls.request.Priority != modelcall.PriorityInteractive {
		t.Errorf("plugin = %q, request = %+v", calls.plugin, calls.request)
	}
}

func TestCallForwardsPreferredRow(t *testing.T) {
	t.Run("preferred with options", func(t *testing.T) {
		calls := &fakeCalls{done: "finish"}
		client := createClient(t, calls, nil, nil)

		_, err := invokeCall(t, client, connect.NewRequest(&v1.ConnectionCallServiceCallRequest{
			PluginId: "md.numen.views.agent.chat", Operation: "acp.task",
			PreferredRow: &v1.PreferredRow{ConnectionId: "c-claude", Options: map[string]string{"model": "opus"}},
		}))

		preferred := calls.request.Preferred
		if err != nil || preferred == nil || preferred.ConnectionID != "c-claude" || preferred.Options["model"] != "opus" || preferred.IsExclusive {
			t.Fatalf("preferred = %+v, %v", preferred, err)
		}
	})

	t.Run("exclusive preferred row", func(t *testing.T) {
		calls := &fakeCalls{done: "finish"}
		client := createClient(t, calls, nil, nil)

		_, err := invokeCall(t, client, connect.NewRequest(&v1.ConnectionCallServiceCallRequest{
			PluginId: "md.numen.views.agent.chat", Operation: "acp.task",
			PreferredRow: &v1.PreferredRow{ConnectionId: "c-claude", IsExclusive: true},
		}))

		preferred := calls.request.Preferred
		if err != nil || preferred == nil || preferred.ConnectionID != "c-claude" || !preferred.IsExclusive {
			t.Fatalf("preferred = %+v, %v, want exclusive row", preferred, err)
		}
	})

	t.Run("absent preferred row", func(t *testing.T) {
		calls := &fakeCalls{done: "finish"}
		client := createClient(t, calls, nil, nil)

		_, err := invokeCall(t, client, connect.NewRequest(&v1.ConnectionCallServiceCallRequest{
			PluginId: "md.numen.views.agent.chat", Operation: "acp.task",
		}))

		if err != nil || calls.request.Preferred != nil {
			t.Fatalf("preferred = %+v, %v, want nil", calls.request.Preferred, err)
		}
	})
}

func TestCallForwardsPriority(t *testing.T) {
	for wire, want := range map[v1.Priority]modelcall.Priority{
		v1.Priority_PRIORITY_INTERACTIVE: modelcall.PriorityInteractive,
		v1.Priority_PRIORITY_BACKGROUND:  modelcall.PriorityBackground,
		v1.Priority_PRIORITY_UNSPECIFIED: modelcall.PriorityBackground,
	} {
		calls := &fakeCalls{}

		_, err := invokeCall(t, createClient(t, calls, nil, nil), connect.NewRequest(&v1.ConnectionCallServiceCallRequest{
			PluginId: "md.numen.views.agent.chat", Operation: "llm.embed", Priority: wire,
		}))

		if err != nil || calls.request.Priority != want {
			t.Errorf("the priority of %v = %v, %v, want %v", wire, calls.request.Priority, err, want)
		}
	}
}

func TestCallEndsWithFailureFrameForServedErrors(t *testing.T) {
	allFailed := &connection.AllFailedError{Failures: []connection.Failure{
		{ConnectionName: "OpenRouter", Reason: "payment required"}, {ConnectionName: "Ollama", Reason: "unavailable"},
	}}
	for name, tc := range map[string]struct {
		calls  connectioncall.Calls
		code   v1.ErrorCode
		frames []string
		detail string
		failed []string
	}{
		"nil calls": {calls: nil, code: v1.ErrorCode_ERROR_CODE_NO_CONNECTION},
		"no row":    {calls: &fakeCalls{err: connection.ErrNoConnection}, code: v1.ErrorCode_ERROR_CODE_NO_CONNECTION},
		"every row": {
			calls: &fakeCalls{err: fmt.Errorf("embed: %w", allFailed)}, code: v1.ErrorCode_ERROR_CODE_ALL_FAILED,
			detail: "OpenRouter: payment required; Ollama: unavailable", failed: []string{"OpenRouter: payment required", "Ollama: unavailable"},
		},
		"every row, one of them during its answer": {
			calls: &fakeCalls{frames: []string{"partial"}, err: allFailed}, code: v1.ErrorCode_ERROR_CODE_ALL_FAILED, frames: []string{"partial"},
			detail: "OpenRouter: payment required; Ollama: unavailable", failed: []string{"OpenRouter: payment required", "Ollama: unavailable"},
		},
		"stopped": {
			calls: &fakeCalls{err: &connection.StoppedError{ConnectionName: "OpenRouter", Reason: "invalid request"}}, code: v1.ErrorCode_ERROR_CODE_STOPPED,
			detail: "OpenRouter: invalid request", failed: []string{"OpenRouter: invalid request"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := invokeCall(t, createClient(t, tc.calls, nil, nil), connect.NewRequest(&v1.ConnectionCallServiceCallRequest{
				PluginId: "md.numen.views.agent.chat", Operation: "llm.complete",
			}))

			if err != nil || got.isDone || got.failure.GetError() != tc.code || got.failure.GetDetail() != tc.detail || !slices.Equal(got.frames, tc.frames) {
				t.Errorf("Call = %+v, %v, want %v after the frames %q", got, err, tc.code, tc.frames)
			}
			var failed []string
			for _, one := range got.failure.GetFailures() {
				failed = append(failed, one.GetConnectionName()+": "+one.GetReason())
			}
			if !slices.Equal(failed, tc.failed) {
				t.Errorf("the failed connections are %q, want %q", failed, tc.failed)
			}
		})
	}
}

func TestCallReturnsStatusErrorForUnservedFailureAndIdentifyError(t *testing.T) {
	t.Run("unserved error", func(t *testing.T) {
		client := createClient(t, &fakeCalls{err: errors.New("settings unreadable")}, nil, nil)

		_, err := invokeCall(t, client, connect.NewRequest(&v1.ConnectionCallServiceCallRequest{Operation: "llm.complete"}))

		if connect.CodeOf(err) != connect.CodeInternal {
			t.Errorf("code = %v, want internal", connect.CodeOf(err))
		}
	})

	t.Run("identify error", func(t *testing.T) {
		calls := &fakeCalls{done: "finish"}
		deny := func(ctx context.Context, _ http.Header, _ string) (context.Context, string, error) {
			return ctx, "", connect.NewError(connect.CodePermissionDenied, errors.New("denied"))
		}
		client := createClient(t, calls, nil, deny)

		_, err := invokeCall(t, client, connect.NewRequest(&v1.ConnectionCallServiceCallRequest{
			PluginId: "md.numen.views.agent.chat", Operation: "llm.complete",
		}))

		if connect.CodeOf(err) != connect.CodePermissionDenied || calls.plugin != "" {
			t.Errorf("code = %v, plugin = %q, want permission denied and no call", connect.CodeOf(err), calls.plugin)
		}
	})
}

func TestListRowsListsRowsOfIdentifiedPlugin(t *testing.T) {
	rows := &fakeRows{}
	client := createClient(t, nil, rows, nil)

	response, err := client.ListRows(t.Context(), connect.NewRequest(&v1.ConnectionCallServiceListRowsRequest{
		PluginId: "md.numen.views.agent.chat", Operation: "acp.task",
	}))
	if err != nil {
		t.Fatal(err)
	}

	listed := response.Msg.GetRows()
	if rows.plugin != "md.numen.views.agent.chat" || rows.operation != "acp.task" || len(listed) != 1 {
		t.Fatalf("plugin = %q, operation = %q, rows = %v", rows.plugin, rows.operation, listed)
	}
	row := listed[0]
	if row.GetConnectionId() != "c-claude" || row.GetConnectionName() != "Claude" || row.GetOptions()["model"] != "opus" {
		t.Errorf("row = %v", row)
	}
	if len(row.GetFields()) != 1 {
		t.Fatalf("fields = %v, want 1", row.GetFields())
	}
	field := row.GetFields()[0]
	if field.GetKey() != "model" || field.GetTitle() != "Model" || field.GetOptionsFrom() != "llm.models" || !field.GetIsRequired() {
		t.Errorf("field = %v", field)
	}
}

func TestListRowsWithNilSourceReturnsEmpty(t *testing.T) {
	client := createClient(t, nil, nil, nil)

	response, err := client.ListRows(t.Context(), connect.NewRequest(&v1.ConnectionCallServiceListRowsRequest{
		PluginId: "md.numen.views.agent.chat", Operation: "acp.task",
	}))

	if err != nil || len(response.Msg.GetRows()) != 0 {
		t.Errorf("ListRows = %v, %v, want empty", response, err)
	}
}

func TestListRowOptionsListsFieldValues(t *testing.T) {
	rows := &fakeRows{}
	client := createClient(t, nil, rows, nil)

	response, err := client.ListRowOptions(t.Context(), connect.NewRequest(&v1.ConnectionCallServiceListRowOptionsRequest{
		PluginId: "md.numen.views.agent.chat", Operation: "acp.task",
		ConnectionId: "c-claude", Field: "reasoning", Options: map[string]string{"model": "opus"},
	}))
	if err != nil {
		t.Fatal(err)
	}

	options := response.Msg.GetOptions()
	if rows.plugin != "md.numen.views.agent.chat" || len(options) != 1 ||
		options[0].GetValue() != "high" || options[0].GetTitle() != "High" || options[0].GetGroup() != "Effort" {
		t.Fatalf("plugin = %q, options = %v", rows.plugin, options)
	}
}

func TestListRowOptionsRejectsUnknownConnectionAndNilSource(t *testing.T) {
	t.Run("unknown connection", func(t *testing.T) {
		client := createClient(t, nil, &fakeRows{}, nil)

		response, err := client.ListRowOptions(t.Context(), connect.NewRequest(&v1.ConnectionCallServiceListRowOptionsRequest{
			PluginId: "md.numen.views.agent.chat", Operation: "acp.task", ConnectionId: "c-other", Field: "model",
		}))

		if err != nil {
			t.Fatalf("unexpected status error: %v", err)
		}
		if response.Msg.GetError() != v1.ErrorCode_ERROR_CODE_NOT_FOUND {
			t.Fatalf("error = %v, want ERROR_CODE_NOT_FOUND", response.Msg.GetError())
		}
	})

	t.Run("nil rows source", func(t *testing.T) {
		client := createClient(t, nil, nil, nil)

		response, err := client.ListRowOptions(t.Context(), connect.NewRequest(&v1.ConnectionCallServiceListRowOptionsRequest{
			PluginId: "md.numen.views.agent.chat", Operation: "acp.task", ConnectionId: "c-claude", Field: "model",
		}))

		if err != nil {
			t.Fatalf("unexpected status error: %v", err)
		}
		if response.Msg.GetError() != v1.ErrorCode_ERROR_CODE_NOT_FOUND {
			t.Fatalf("error = %v, want ERROR_CODE_NOT_FOUND", response.Msg.GetError())
		}
	})
}

func TestCancelCallEndsRunningCallForMatchingPluginAndCallID(t *testing.T) {
	calls := &fakeCalls{started: make(chan struct{})}
	client := createClient(t, calls, nil, nil)
	ended := make(chan error, 1)
	go func() {
		_, err := invokeCall(t, client, connect.NewRequest(&v1.ConnectionCallServiceCallRequest{
			PluginId: "md.numen.views.agent.chat", Operation: "acp.task", CallId: "call-1",
		}))
		ended <- err
	}()
	<-calls.started

	if _, err := client.CancelCall(t.Context(), connect.NewRequest(&v1.CancelCallRequest{
		PluginId: "md.numen.other", CallId: "call-1",
	})); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-ended:
		t.Fatalf("cancel from another plugin ended the call: %v", err)
	default:
	}

	if _, err := client.CancelCall(t.Context(), connect.NewRequest(&v1.CancelCallRequest{
		PluginId: "md.numen.views.agent.chat", CallId: "call-1",
	})); err != nil {
		t.Fatal(err)
	}

	if err := <-ended; connect.CodeOf(err) != connect.CodeCanceled {
		t.Errorf("call ended with %v, want canceled", err)
	}
}
