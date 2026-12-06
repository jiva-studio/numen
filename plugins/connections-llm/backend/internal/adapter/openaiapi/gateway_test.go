package openaiapi

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/logs"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	"github.com/jiva-studio/numen/plugins/connections-llm/backend/domain/address"
	"github.com/jiva-studio/numen/plugins/connections-llm/backend/domain/servicetype"
)

type errReader struct {
	err error
}

func (r errReader) Read([]byte) (int, error) {
	return 0, r.err
}

type stepClock struct {
	times []time.Time
	index atomic.Int32
}

func (c *stepClock) Now() time.Time {
	i := int(c.index.Add(1) - 1)
	if i >= len(c.times) {
		return c.times[len(c.times)-1]
	}
	return c.times[i]
}

type failureRecord struct {
	operation string
	failure   string
	status    int
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type blockingBody struct {
	ctx    context.Context
	closed chan struct{}
	once   sync.Once
}

func (b *blockingBody) Read([]byte) (int, error) {
	select {
	case <-b.ctx.Done():
		return 0, b.ctx.Err()
	case <-b.closed:
		return 0, io.ErrClosedPipe
	}
}

func (b *blockingBody) Close() error {
	b.once.Do(func() { close(b.closed) })
	return nil
}

func TestStreamReadLinesStopsOnError(t *testing.T) {
	reader := bufio.NewReader(strings.NewReader("line1\n"))
	lines := readLines(t.Context(), reader)

	first, ok := <-lines
	if !ok || string(first.raw) != "line1\n" || first.err != nil {
		t.Fatalf("first = %+v, ok=%v", first, ok)
	}
	second, ok := <-lines
	if !ok || !errors.Is(second.err, io.EOF) {
		t.Fatalf("second = %+v, ok=%v", second, ok)
	}
	if _, stillOpen := <-lines; stillOpen {
		t.Error("expected lines channel to close after error")
	}
}

func TestStreamIsWholeReply(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  bool
	}{
		{"object", `{"choices":[]}`, true},
		{"whitespace_object", " \t\r\n{\"choices\":[]}", true},
		{"sse", "data: {}\n\n", false},
		{"whitespace_sse", "  \n data: {}\n\n", false},
		{"empty", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isWholeReply(bufio.NewReader(strings.NewReader(tc.input))); got != tc.want {
				t.Errorf("isWholeReply(%q) = %v, want %v", tc.input, got, tc.want)
			}
		})
	}
}

func TestStreamReadWholeReply(t *testing.T) {
	t.Run("reader_error", func(t *testing.T) {
		boom := errors.New("read failed")
		state := &chatReader{send: func(*llm.ChatFrame) error { return nil }, reason: llm.FinishReason_FINISH_REASON_STOP}
		_, err := readWholeReply(bufio.NewReader(errReader{err: boom}), state)
		if !errors.Is(err, boom) {
			t.Errorf("err = %v, want %v", err, boom)
		}
	})

	t.Run("invalid_json", func(t *testing.T) {
		state := &chatReader{send: func(*llm.ChatFrame) error { return nil }, reason: llm.FinishReason_FINISH_REASON_STOP}
		_, err := readWholeReply(bufio.NewReader(strings.NewReader("{bad")), state)
		if err == nil {
			t.Error("expected error for invalid json")
		}
	})

	t.Run("missing_finish", func(t *testing.T) {
		state := &chatReader{send: func(*llm.ChatFrame) error { return nil }, reason: llm.FinishReason_FINISH_REASON_STOP}
		_, err := readWholeReply(bufio.NewReader(strings.NewReader(`{"choices":[{"message":{"content":"hi"}}]}`)), state)
		if !errors.Is(err, errStreamEnded) {
			t.Errorf("err = %v, want errStreamEnded", err)
		}
	})

	t.Run("message_and_tool_calls", func(t *testing.T) {
		var frames []*llm.ChatFrame
		state := &chatReader{
			send: func(f *llm.ChatFrame) error {
				frames = append(frames, f)
				return nil
			},
			reason: llm.FinishReason_FINISH_REASON_STOP,
		}
		payload := `{"choices":[{"message":{"content":"hello","tool_calls":[{"id":"c1","function":{"name":"fn","arguments":""}}]},"finish_reason":"stop"}]}`
		finish, err := readWholeReply(bufio.NewReader(strings.NewReader(payload)), state)
		if err != nil {
			t.Fatal(err)
		}
		if finish.GetReason() != llm.FinishReason_FINISH_REASON_TOOL_CALLS {
			t.Errorf("reason = %v, want TOOL_CALLS", finish.GetReason())
		}
		if len(frames) != 2 || frames[0].GetTextDelta() != "hello" || frames[1].GetToolCall().GetArgumentsJson() != "{}" {
			t.Errorf("frames = %+v", frames)
		}
	})

	t.Run("message_send_error", func(t *testing.T) {
		boom := errors.New("send failed")
		state := &chatReader{send: func(*llm.ChatFrame) error { return boom }, reason: llm.FinishReason_FINISH_REASON_STOP}
		payload := `{"choices":[{"message":{"content":"hello"},"finish_reason":"stop"}]}`
		_, err := readWholeReply(bufio.NewReader(strings.NewReader(payload)), state)
		se, ok := errors.AsType[*sendError](err)
		if !ok || !errors.Is(se.err, boom) {
			t.Errorf("err = %v, want sendError wrapping boom", err)
		}
	})
}

func TestStreamAwaitFirstByteAndLine(t *testing.T) {
	t.Run("first_byte_timeout", func(t *testing.T) {
		pr, pw := io.Pipe()
		t.Cleanup(func() {
			if err := pr.Close(); err != nil {
				t.Error(err)
			}
			if err := pw.Close(); err != nil {
				t.Error(err)
			}
		})
		isWhole, err := awaitFirstByte(t.Context(), bufio.NewReader(pr), 15*time.Millisecond)
		if isWhole || !errors.Is(err, errSilent) {
			t.Errorf("awaitFirstByte = (%v, %v), want (false, errSilent)", isWhole, err)
		}
	})

	t.Run("first_byte_canceled", func(t *testing.T) {
		pr, pw := io.Pipe()
		t.Cleanup(func() {
			if err := pr.Close(); err != nil {
				t.Error(err)
			}
			if err := pw.Close(); err != nil {
				t.Error(err)
			}
		})
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		isWhole, err := awaitFirstByte(ctx, bufio.NewReader(pr), time.Second)
		if isWhole || !errors.Is(err, context.Canceled) {
			t.Errorf("awaitFirstByte = (%v, %v), want (false, context.Canceled)", isWhole, err)
		}
	})

	t.Run("read_chat_stream_first_byte_error", func(t *testing.T) {
		pr, pw := io.Pipe()
		t.Cleanup(func() {
			if err := pr.Close(); err != nil {
				t.Error(err)
			}
			if err := pw.Close(); err != nil {
				t.Error(err)
			}
		})
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		_, err := readChatStream(ctx, bufio.NewReader(pr), time.Second, func(*llm.ChatFrame) error { return nil })
		if !errors.Is(err, context.Canceled) {
			t.Errorf("err = %v, want context.Canceled", err)
		}
	})

	t.Run("await_line_canceled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		lines := make(chan streamLine)
		_, err := awaitLine(ctx, lines, time.Second)
		if !errors.Is(err, context.Canceled) {
			t.Errorf("err = %v, want context.Canceled", err)
		}
	})

	t.Run("await_line_timeout", func(t *testing.T) {
		lines := make(chan streamLine)
		_, err := awaitLine(t.Context(), lines, 15*time.Millisecond)
		if !errors.Is(err, errSilent) {
			t.Errorf("err = %v, want errSilent", err)
		}
	})
}

func TestStreamTakeLineAndFlush(t *testing.T) {
	t.Run("multiline_data_and_eof", func(t *testing.T) {
		var texts []string
		state := &chatReader{
			send: func(f *llm.ChatFrame) error {
				texts = append(texts, f.GetTextDelta())
				return nil
			},
		}
		var buf bytes.Buffer
		if err := state.takeLine(&buf, streamLine{raw: []byte("data: {\"choices\":[{\"delta\":\n")}); err != nil {
			t.Fatal(err)
		}
		if buf.Len() == 0 {
			t.Fatal("expected buffered data before blank line")
		}
		if err := state.takeLine(&buf, streamLine{raw: []byte("data: {\"content\":\"ok\"},\"finish_reason\":\"stop\"}]}\n")}); err != nil {
			t.Fatal(err)
		}
		if err := state.takeLine(&buf, streamLine{raw: []byte("\n")}); err != nil {
			t.Fatal(err)
		}
		if !state.isDone || len(texts) != 1 || texts[0] != "ok" {
			t.Fatalf("isDone=%v texts=%v", state.isDone, texts)
		}
		// EOF after done returns nil.
		if err := state.takeLine(&buf, streamLine{err: io.EOF}); err != nil {
			t.Errorf("eof after done = %v, want nil", err)
		}
	})

	t.Run("eof_before_done", func(t *testing.T) {
		state := &chatReader{send: func(*llm.ChatFrame) error { return nil }}
		var buf bytes.Buffer
		err := state.takeLine(&buf, streamLine{err: io.EOF})
		if !errors.Is(err, errStreamEnded) {
			t.Errorf("err = %v, want errStreamEnded", err)
		}
	})

	t.Run("custom_read_err", func(t *testing.T) {
		boom := errors.New("broken pipe")
		state := &chatReader{send: func(*llm.ChatFrame) error { return nil }}
		var buf bytes.Buffer
		err := state.takeLine(&buf, streamLine{err: boom})
		if !errors.Is(err, boom) {
			t.Errorf("err = %v, want boom", err)
		}
	})

	t.Run("flush_done_without_and_with_finish", func(t *testing.T) {
		state := &chatReader{send: func(*llm.ChatFrame) error { return nil }}
		var empty bytes.Buffer
		if err := state.flush(&empty); err != nil {
			t.Errorf("flush empty = %v, want nil", err)
		}

		var doneBuf bytes.Buffer
		doneBuf.WriteString("[DONE]")
		if err := state.flush(&doneBuf); !errors.Is(err, errStreamEnded) {
			t.Errorf("flush [DONE] without finish = %v, want errStreamEnded", err)
		}

		state.finish = "stop"
		doneBuf.WriteString("[DONE]")
		if err := state.flush(&doneBuf); err != nil {
			t.Errorf("flush [DONE] with finish = %v, want nil", err)
		}
	})
}

func TestStreamReadToolCallsAndErrors(t *testing.T) {
	if maxStreamedCalls != 128 {
		t.Fatalf("maxStreamedCalls = %d, want 128", maxStreamedCalls)
	}

	t.Run("error_field_variants", func(t *testing.T) {
		state := &chatReader{send: func(*llm.ChatFrame) error { return nil }}
		if err := state.read([]byte(`{"error":null,"choices":[]}`)); err != nil {
			t.Errorf("null error = %v, want nil", err)
		}
		err := state.read([]byte(`{"error":{"code":429}}`))
		se, ok := errors.AsType[*streamError](err)
		if !ok {
			t.Fatalf("err = %v, want *streamError", err)
		}
		if _, isTryNext := connection.IsTryNext(se.err); !isTryNext {
			t.Errorf("429 stream error = %v, want try-next", se.err)
		}
		err = state.read([]byte(`{"error":{"message":"oops"}}`))
		se, ok = errors.AsType[*streamError](err)
		if !ok || !connection.IsStop(se.err) {
			t.Errorf("unstructured stream error = %v, want stop streamError", err)
		}
	})

	t.Run("tool_call_index_bounds", func(t *testing.T) {
		state := &chatReader{send: func(*llm.ChatFrame) error { return nil }}
		if err := state.read([]byte(`{"choices":[{"delta":{"tool_calls":[{"index":-1,"id":"a"}]}}]}`)); err == nil {
			t.Error("expected error for index -1")
		}
		if err := state.read([]byte(`{"choices":[{"delta":{"tool_calls":[{"index":128,"id":"a"}]}}]}`)); err == nil {
			t.Error("expected error for index 128")
		}
		if err := state.read([]byte(`{"choices":[{"delta":{"tool_calls":[{"index":127,"id":"ok","function":{"name":"f","arguments":"{}"}}]}}]}`)); err != nil {
			t.Errorf("index 127 failed: %v", err)
		}
	})

	t.Run("sparse_tool_calls_and_finish_reasons", func(t *testing.T) {
		var emitted []*llm.ToolCall
		state := &chatReader{
			send: func(f *llm.ChatFrame) error {
				if tc := f.GetToolCall(); tc != nil {
					emitted = append(emitted, tc)
				}
				return nil
			},
		}
		// Index 0 left empty (skipped), index 1 has only ID, index 2 has only Name.
		if err := state.merge([]streamPiece{
			{Index: 1, ID: "id-only"},
			{Index: 2, Function: struct {
				Name      string `json:"name"`
				Arguments string `json:"arguments"`
			}{Name: "name-only", Arguments: "  "}},
		}); err != nil {
			t.Fatal(err)
		}
		state.finish = "stop"
		if err := state.end(); err != nil {
			t.Fatal(err)
		}
		if len(emitted) != 2 || emitted[0].GetId() != "id-only" || emitted[1].GetName() != "name-only" || emitted[1].GetArgumentsJson() != "{}" {
			t.Errorf("emitted = %+v", emitted)
		}
		if state.reason != llm.FinishReason_FINISH_REASON_TOOL_CALLS {
			t.Errorf("reason = %v, want TOOL_CALLS", state.reason)
		}
	})

	t.Run("end_send_error", func(t *testing.T) {
		boom := errors.New("frame rejected")
		state := &chatReader{
			send:   func(*llm.ChatFrame) error { return boom },
			calls:  []*llm.ToolCall{{Id: "1", Name: "f", ArgumentsJson: "{}"}},
			finish: "stop",
		}
		err := state.end()
		se, ok := errors.AsType[*sendError](err)
		if !ok || !errors.Is(se.err, boom) {
			t.Errorf("err = %v, want sendError wrapping boom", err)
		}
	})

	t.Run("finish_reason_mapping", func(t *testing.T) {
		cases := []struct {
			finish string
			want   llm.FinishReason
		}{
			{"stop", llm.FinishReason_FINISH_REASON_STOP},
			{"length", llm.FinishReason_FINISH_REASON_LENGTH},
			{"tool_calls", llm.FinishReason_FINISH_REASON_TOOL_CALLS},
			{"function_call", llm.FinishReason_FINISH_REASON_TOOL_CALLS},
		}
		for _, tc := range cases {
			state := &chatReader{send: func(*llm.ChatFrame) error { return nil }, finish: tc.finish}
			if err := state.end(); err != nil {
				t.Fatal(err)
			}
			if state.reason != tc.want {
				t.Errorf("finish %q => reason %v, want %v", tc.finish, state.reason, tc.want)
			}
		}
	})
}

func TestSendHelpersAndReadTarget(t *testing.T) {
	t.Run("read_target_cases", func(t *testing.T) {
		canceled, cancel := context.WithCancel(t.Context())
		cancel()
		resolved, err := readTarget(canceled, connection.Call{Type: servicetype.OpenAI})
		isLoopback := resolved.isLoopbackRequired
		if !errors.Is(err, context.Canceled) || isLoopback {
			t.Errorf("canceled: isLoopback=%v err=%v", isLoopback, err)
		}

		resolved, err = readTarget(t.Context(), connection.Call{Type: "unknown"})
		isLoopback = resolved.isLoopbackRequired
		if !connection.IsStop(err) || isLoopback {
			t.Errorf("unknown type: isLoopback=%v err=%v", isLoopback, err)
		}

		// Non-loopback HTTP with key is rejected by address.Parse.
		resolved, err = readTarget(t.Context(), connection.Call{
			Type:    servicetype.OpenAI,
			Fields:  map[string]string{servicetype.FieldBaseURL: "http://example.com/v1"},
			Secrets: map[string]connection.Secret{servicetype.SecretAPIKey: {Value: "k"}},
		})
		isLoopback = resolved.isLoopbackRequired
		if !connection.IsStop(err) || isLoopback {
			t.Errorf("http+key remote: isLoopback=%v err=%v", isLoopback, err)
		}

		// Non-loopback HTTP without key is allowed, loopback not required.
		resolved, err = readTarget(t.Context(), connection.Call{
			Type:   servicetype.OpenAI,
			Fields: map[string]string{servicetype.FieldBaseURL: "http://example.com/v1"},
		})
		isLoopback = resolved.isLoopbackRequired
		if err != nil || isLoopback {
			t.Errorf("http remote no key: isLoopback=%v err=%v", isLoopback, err)
		}

		// Loopback HTTP with key requires loopback.
		resolved, err = readTarget(t.Context(), connection.Call{
			Type:    servicetype.OpenAI,
			Fields:  map[string]string{servicetype.FieldBaseURL: "http://127.0.0.1:8080/v1"},
			Secrets: map[string]connection.Secret{servicetype.SecretAPIKey: {Value: "k"}},
		})
		key, isLoopback := resolved.key, resolved.isLoopbackRequired
		if err != nil || !isLoopback || key != "k" {
			t.Errorf("http loopback+key: isLoopback=%v key=%q err=%v", isLoopback, key, err)
		}

		// HTTPS with key does not require loopback.
		resolved, err = readTarget(t.Context(), connection.Call{
			Type:    servicetype.OpenAI,
			Fields:  map[string]string{servicetype.FieldBaseURL: "https://api.openai.com/v1"},
			Secrets: map[string]connection.Secret{servicetype.SecretAPIKey: {Value: "k"}},
		})
		isLoopback = resolved.isLoopbackRequired
		if err != nil || isLoopback {
			t.Errorf("https+key: isLoopback=%v err=%v", isLoopback, err)
		}
	})

	t.Run("transport_failure_classification", func(t *testing.T) {
		if got := getTransportFailure(context.DeadlineExceeded); got != failureTimeout {
			t.Errorf("getTransportFailure(DeadlineExceeded) = %q, want %q", got, failureTimeout)
		}
		if got := getTransportFailure(errors.New("reset")); got != "transport" {
			t.Errorf("getTransportFailure(other) = %q, want transport", got)
		}
		wait, isTryNext := connection.IsTryNext(classifyTransportError(t.Context(), errors.New("eof")))
		if !isTryNext || wait != 0 {
			t.Errorf("classifyTransportError = (tryNext=%v, wait=%v), want (true, 0)", isTryNext, wait)
		}
	})

	t.Run("new_request_headers_and_errors", func(t *testing.T) {
		base, err := url.Parse("https://api.example.com/v1/")
		if err != nil {
			t.Fatal(err)
		}
		base.RawPath = "/v1%2F"

		req, err := newRequest(t.Context(), endpoint{http.MethodGet, "/models?a=1"}, base, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		if req.URL.RawPath != "" || req.Header.Get("Accept") != "application/json" || req.Header.Get("Content-Type") != "" || req.Header.Get("Authorization") != "" {
			t.Errorf("GET req headers=%v rawPath=%q", req.Header, req.URL.RawPath)
		}

		reqPost, err := newRequest(t.Context(), endpoint{http.MethodPost, "/chat"}, base, "tok", map[string]string{"a": "b"})
		if err != nil {
			t.Fatal(err)
		}
		if reqPost.Header.Get("Content-Type") != "application/json" || reqPost.Header.Get("Authorization") != "Bearer tok" {
			t.Errorf("POST req headers=%v", reqPost.Header)
		}

		if _, err := newRequest(t.Context(), endpoint{http.MethodPost, "/chat"}, base, "", make(chan int)); err == nil {
			t.Error("expected marshal error for channel body")
		}
		if _, err := newRequest(t.Context(), endpoint{"BAD METHOD", "/chat"}, base, "", nil); err == nil {
			t.Error("expected error for invalid HTTP method")
		}
	})
}

func TestGatewaySendStatusAndErrors(t *testing.T) {
	t.Run("status_boundaries_and_invalid_json", func(t *testing.T) {
		var status atomic.Int32
		var bodyText atomic.Pointer[string]
		initial := `{"ok":true}`
		bodyText.Store(&initial)
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(int(status.Load()))
			if _, err := io.WriteString(w, *bodyText.Load()); err != nil {
				t.Error(err)
			}
		}))
		t.Cleanup(server.Close)

		gw := New(clock.System{})
		t.Cleanup(gw.Close)
		var failures []failureRecord
		gw.SetFailureReporter(func(_ context.Context, op, fail string, code int) {
			failures = append(failures, failureRecord{operation: op, failure: fail, status: code})
		})
		var traced []entry
		gw.SetTracer(func(_ context.Context, level logs.Level, msg string, props map[string]any) {
			traced = append(traced, entry{level: level, message: msg, properties: props})
		})
		call := connection.Call{Type: servicetype.OpenAI, Fields: map[string]string{servicetype.FieldBaseURL: server.URL}}
		var out map[string]any

		for _, okCode := range []int{200, 299} {
			status.Store(checkedint.ClampInt32(okCode))
			if err := gw.send(t.Context(), call, time.Second, endpoint{http.MethodGet, "/models"}, nil, &out); err != nil {
				t.Errorf("status %d failed: %v", okCode, err)
			}
		}
		failures = nil
		traced = nil
		status.Store(http.StatusMultipleChoices)
		err := gw.send(t.Context(), call, time.Second, endpoint{http.MethodGet, "/models"}, nil, &out)
		if err == nil || len(failures) != 1 || failures[0].failure != "http_status" || failures[0].status != http.StatusMultipleChoices {
			t.Errorf("status 300: err=%v failures=%+v", err, failures)
		}
		hasRespTrace := false
		for _, e := range traced {
			if e.message == "Connection response received" {
				hasRespTrace = true
			}
		}
		if !hasRespTrace {
			t.Error("status 300: expected response trace entry")
		}

		// 199 boundary via RoundTripper so net/http does not treat 1xx as an informational wire header.
		gw199 := New(clock.System{})
		t.Cleanup(gw199.Close)
		gw199.clients.general = &http.Client{
			Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: 199, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(""))}, nil
			}),
		}
		var failures199 []failureRecord
		gw199.SetFailureReporter(func(_ context.Context, op, fail string, code int) {
			failures199 = append(failures199, failureRecord{operation: op, failure: fail, status: code})
		})
		if err := gw199.send(t.Context(), call, time.Second, endpoint{http.MethodGet, "/models"}, nil, &out); err == nil ||
			len(failures199) != 1 || failures199[0].failure != "http_status" || failures199[0].status != 199 {
			t.Errorf("status 199: err=%v failures=%+v", err, failures199)
		}

		// Invalid JSON body on 200.
		failures = nil
		status.Store(http.StatusOK)
		badJSON := "not-json"
		bodyText.Store(&badJSON)
		err = gw.send(t.Context(), call, time.Second, endpoint{http.MethodGet, "/models"}, nil, &out)
		if !connection.IsStop(err) || len(failures) != 1 || failures[0].failure != "invalid_response" || failures[0].status != 200 {
			t.Errorf("invalid json: err=%v failures=%+v", err, failures)
		}

		// Marshal failure in send.
		err = gw.send(t.Context(), call, time.Second, endpoint{http.MethodPost, "/models"}, make(chan int), &out)
		if !connection.IsStop(err) {
			t.Errorf("marshal failure: err=%v, want stop", err)
		}
	})

	t.Run("transport_error_reported_and_traced", func(t *testing.T) {
		server := httptest.NewServer(http.NotFoundHandler())
		deadURL := server.URL
		server.Close()

		gw := New(clock.System{})
		t.Cleanup(gw.Close)
		var failures []failureRecord
		gw.SetFailureReporter(func(_ context.Context, op, fail string, code int) {
			failures = append(failures, failureRecord{operation: op, failure: fail, status: code})
		})
		var traced []entry
		gw.SetTracer(func(_ context.Context, level logs.Level, msg string, props map[string]any) {
			traced = append(traced, entry{level: level, message: msg, properties: props})
		})
		call := connection.Call{Type: servicetype.OpenAI, Fields: map[string]string{servicetype.FieldBaseURL: deadURL}}
		var out map[string]any
		err := gw.send(t.Context(), call, time.Second, endpoint{http.MethodGet, "/models"}, nil, &out)
		if _, isTryNext := connection.IsTryNext(err); !isTryNext {
			t.Errorf("err = %v, want try-next", err)
		}
		if len(failures) != 1 || failures[0].failure != "transport" || failures[0].status != 0 {
			t.Errorf("failures = %+v", failures)
		}
		last := traced[len(traced)-1]
		if last.level != logs.Warning || last.properties["stage"] != "request" || last.properties["status"] != 0 {
			t.Errorf("last trace = %+v", last)
		}
	})
}

func TestGatewayChatStatusesAndErrors(t *testing.T) {
	t.Run("new_stream_message_content_rules", func(t *testing.T) {
		m1 := newStreamMessage(&llm.ChatMessage{Role: "user", Text: ""})
		if m1.Content == nil || *m1.Content != "" {
			t.Errorf("empty user message should have empty string content: %+v", m1)
		}
		m2 := newStreamMessage(&llm.ChatMessage{Role: "assistant", Text: "", ToolCalls: []*llm.ToolCall{{Id: "1", Name: "f", ArgumentsJson: "{}"}}})
		if m2.Content != nil || len(m2.ToolCalls) != 1 {
			t.Errorf("assistant tool-only message should have nil content: %+v", m2)
		}
		m3 := newStreamMessage(&llm.ChatMessage{Role: "assistant", Text: "thinking", ToolCalls: []*llm.ToolCall{{Id: "1", Name: "f", ArgumentsJson: "{}"}}})
		if m3.Content == nil || *m3.Content != "thinking" {
			t.Errorf("assistant text+tool message should keep content: %+v", m3)
		}
	})

	t.Run("chat_http_status_and_stream_errors", func(t *testing.T) {
		var mode atomic.Pointer[string]
		initMode := "status_300"
		mode.Store(&initMode)

		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			switch *mode.Load() {
			case "status_300":
				w.WriteHeader(http.StatusMultipleChoices)
			case "status_299":
				w.WriteHeader(299)
				if _, err := io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"},\"finish_reason\":\"stop\"}]}\n\n"); err != nil {
					t.Error(err)
				}
			case "stream_error":
				w.WriteHeader(http.StatusOK)
				if _, err := io.WriteString(w, "data: {\"error\":{\"code\":429}}\n\n"); err != nil {
					t.Error(err)
				}
			case "stream_ended":
				w.WriteHeader(http.StatusOK)
				if _, err := io.WriteString(w, "data: [DONE]\n\n"); err != nil {
					t.Error(err)
				}
			}
		}))
		t.Cleanup(server.Close)

		gw := New(clock.System{})
		t.Cleanup(gw.Close)
		var failures []failureRecord
		gw.SetFailureReporter(func(_ context.Context, op, fail string, code int) {
			failures = append(failures, failureRecord{operation: op, failure: fail, status: code})
		})
		call := connection.Call{Type: servicetype.OpenAI, Fields: map[string]string{servicetype.FieldBaseURL: server.URL}}
		req := &llm.ChatRequest{Messages: []*llm.ChatMessage{{Role: "user", Text: "hi"}}}

		for _, tc := range []struct {
			mode        string
			wantFailure string
			wantStatus  int
		}{
			{"status_300", "http_status", http.StatusMultipleChoices},
			{"stream_error", "stream", http.StatusOK},
			{"stream_ended", "stream", http.StatusOK},
		} {
			failures = nil
			m := tc.mode
			mode.Store(&m)
			_, err := gw.Chat(t.Context(), call, time.Second, req, func(*llm.ChatFrame) error { return nil })
			if err == nil {
				t.Errorf("%s: expected error", tc.mode)
			}
			if len(failures) != 1 || failures[0].operation != "/chat/completions" || failures[0].failure != tc.wantFailure || failures[0].status != tc.wantStatus {
				t.Errorf("%s: failures = %+v, want (%q, %d)", tc.mode, failures, tc.wantFailure, tc.wantStatus)
			}
			if tc.mode == "stream_ended" {
				wait, isTryNext := connection.IsTryNext(err)
				if !isTryNext || wait != 0 {
					t.Errorf("%s: err = %v, want try-next with wait 0", tc.mode, err)
				}
			}
		}

		// 199 status boundary via RoundTripper.
		gw199 := New(clock.System{})
		t.Cleanup(gw199.Close)
		gw199.clients.general = &http.Client{
			Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: 199, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(""))}, nil
			}),
		}
		var failures199 []failureRecord
		gw199.SetFailureReporter(func(_ context.Context, op, fail string, code int) {
			failures199 = append(failures199, failureRecord{operation: op, failure: fail, status: code})
		})
		if _, err := gw199.Chat(t.Context(), call, time.Second, req, func(*llm.ChatFrame) error { return nil }); err == nil ||
			len(failures199) != 1 || failures199[0].operation != "/chat/completions" || failures199[0].failure != "http_status" || failures199[0].status != 199 {
			t.Errorf("status_199: err=%v failures=%+v", err, failures199)
		}

		// open_timeout via RoundTripper blocking until openStream cancels the request context.
		openTimeoutGW := New(clock.System{})
		t.Cleanup(openTimeoutGW.Close)
		openTimeoutGW.clients.general = &http.Client{
			Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				<-r.Context().Done()
				return nil, r.Context().Err()
			}),
		}
		var openFailures []failureRecord
		openTimeoutGW.SetFailureReporter(func(_ context.Context, op, fail string, code int) {
			openFailures = append(openFailures, failureRecord{operation: op, failure: fail, status: code})
		})
		_, openErr := openTimeoutGW.Chat(t.Context(), call, 25*time.Millisecond, req, func(*llm.ChatFrame) error { return nil })
		openWait, openTryNext := connection.IsTryNext(openErr)
		if !openTryNext || openWait != 0 || len(openFailures) != 1 ||
			openFailures[0].operation != "/chat/completions" || openFailures[0].failure != "timeout" || openFailures[0].status != 0 {
			t.Errorf("open_timeout: err=%v (tryNext=%v wait=%v) failures=%+v", openErr, openTryNext, openWait, openFailures)
		}

		// Silent stream after 200 headers delivered synchronously via RoundTripper.
		silentGW := New(clock.System{})
		t.Cleanup(silentGW.Close)
		silentGW.clients.general = &http.Client{
			Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{},
					Body:       &blockingBody{ctx: r.Context(), closed: make(chan struct{})},
				}, nil
			}),
		}
		var silentFailures []failureRecord
		silentGW.SetFailureReporter(func(_ context.Context, op, fail string, code int) {
			silentFailures = append(silentFailures, failureRecord{operation: op, failure: fail, status: code})
		})
		_, err := silentGW.Chat(t.Context(), call, 25*time.Millisecond, req, func(*llm.ChatFrame) error { return nil })
		wait, isTryNext := connection.IsTryNext(err)
		if !isTryNext || wait != 0 || len(silentFailures) != 1 ||
			silentFailures[0].operation != "/chat/completions" || silentFailures[0].failure != "timeout" || silentFailures[0].status != http.StatusOK {
			t.Errorf("silent_stream: err=%v (tryNext=%v wait=%v) failures=%+v", err, isTryNext, wait, silentFailures)
		}

		// 299 succeeds without reporting failure.
		failures = nil
		m299 := "status_299"
		mode.Store(&m299)
		finish, err := gw.Chat(t.Context(), call, time.Second, req, func(*llm.ChatFrame) error { return nil })
		if err != nil || finish.GetReason() != llm.FinishReason_FINISH_REASON_STOP || len(failures) != 0 {
			t.Errorf("status_299: finish=%v err=%v failures=%+v", finish, err, failures)
		}

		// Canceled context suppresses failure reporting.
		failures = nil
		canceled, cancel := context.WithCancel(t.Context())
		cancel()
		gw.report(canceled, "/chat/completions", "transport", 0)
		if len(failures) != 0 {
			t.Errorf("canceled report recorded %+v", failures)
		}
	})
}

func TestGatewayAnswerBoundsEmbedAndListModels(t *testing.T) {
	t.Run("answer_bounds", func(t *testing.T) {
		bOpenAI := newAnswerBounds(connection.Call{
			Type:    servicetype.OpenAI,
			Options: map[string]string{llm.OptionReasoning: "medium"},
		}, 256)
		if bOpenAI.MaxTokens != 0 || bOpenAI.MaxCompletionTokens != 256 || bOpenAI.ReasoningEffort != "medium" || bOpenAI.Reasoning != nil {
			t.Errorf("OpenAI bounds = %+v", bOpenAI)
		}

		bRouter := newAnswerBounds(connection.Call{
			Type:    servicetype.OpenRouter,
			Options: map[string]string{llm.OptionReasoning: "high"},
		}, 128)
		if bRouter.MaxTokens != 128 || bRouter.MaxCompletionTokens != 0 || bRouter.ReasoningEffort != "" || bRouter.Reasoning == nil || bRouter.Reasoning.Effort != "high" {
			t.Errorf("OpenRouter bounds = %+v", bRouter)
		}

		bRouterEmpty := newAnswerBounds(connection.Call{Type: servicetype.OpenRouter}, 64)
		if bRouterEmpty.Reasoning != nil || bRouterEmpty.ReasoningEffort != "" {
			t.Errorf("OpenRouter empty reasoning = %+v", bRouterEmpty)
		}
	})

	t.Run("embed_index_validation", func(t *testing.T) {
		var payload atomic.Pointer[string]
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			if _, err := io.WriteString(w, *payload.Load()); err != nil {
				t.Error(err)
			}
		}))
		t.Cleanup(server.Close)
		gw := New(clock.System{})
		t.Cleanup(gw.Close)
		call := connection.Call{Type: servicetype.OpenAI, Fields: map[string]string{servicetype.FieldBaseURL: server.URL}}

		badPayloads := []string{
			`{"data":[{"index":-1,"embedding":[1]}]}`,
			`{"data":[{"index":1,"embedding":[1]}]}`,
			`{"data":[{"index":0,"embedding":[1]},{"index":0,"embedding":[2]}]}`,
			`{"data":[{"index":0,"embedding":[]}]}`,
		}
		for i, p := range badPayloads {
			pCopy := p
			payload.Store(&pCopy)
			texts := []string{"a"}
			if i == 2 {
				texts = []string{"a", "b"}
			}
			_, err := gw.Embed(t.Context(), call, time.Second, texts)
			if !connection.IsStop(err) {
				t.Errorf("bad payload %d: err = %v, want stop", i, err)
			}
		}

		validPayload := `{"data":[{"index":1,"embedding":[2]},{"index":0,"embedding":[1]}]}`
		payload.Store(&validPayload)
		vecs, err := gw.Embed(t.Context(), call, time.Second, []string{"a", "b"})
		if err != nil || len(vecs) != 2 || vecs[0][0] != 1 || vecs[1][0] != 2 {
			t.Errorf("valid embed = (%v, %v)", vecs, err)
		}
	})

	t.Run("list_models_unlisted_and_modalities", func(t *testing.T) {
		gw := New(clock.System{})
		t.Cleanup(gw.Close)
		models, err := gw.ListModels(t.Context(), connection.Call{Type: servicetype.OpenRouter}, time.Second, []string{"other"})
		if err != nil || models == nil || len(models) != 0 {
			t.Errorf("unlisted models = (%#v, %v), want non-nil empty slice", models, err)
		}

		if !canGenerateText(nil) || !canGenerateText([]string{}) || !canGenerateText([]string{"text"}) || canGenerateText([]string{"image"}) {
			t.Error("canGenerateText mismatch")
		}
		if !canRerank([]string{"rerank"}) || canRerank([]string{"text"}) || canRerank(nil) {
			t.Error("canRerank mismatch")
		}
	})
}

func TestTraceEdgeCasesAndControlDial(t *testing.T) {
	if maxLoggedBodyBytes != 2048 {
		t.Fatalf("maxLoggedBodyBytes = %d, want 2048", maxLoggedBodyBytes)
	}

	exact := strings.Repeat("a", maxLoggedBodyBytes)
	if got := truncateBody([]byte(exact), ""); got != exact {
		t.Errorf("exact length body was modified: len=%d", len(got))
	}
	over := strings.Repeat("b", maxLoggedBodyBytes+1)
	if got := truncateBody([]byte(over), ""); got != strings.Repeat("b", maxLoggedBodyBytes)+"…" {
		t.Errorf("over length body = len %d", len(got))
	}

	// Elapsed ms and empty bodies in traceRequest / traceResponse.
	t0 := time.Date(2026, time.March, 1, 12, 0, 0, 0, time.UTC)
	clk := &stepClock{times: []time.Time{t0, t0.Add(42 * time.Millisecond)}}
	gw := New(clk)
	t.Cleanup(gw.Close)
	var entries []entry
	gw.SetTracer(func(_ context.Context, level logs.Level, msg string, props map[string]any) {
		entries = append(entries, entry{level: level, message: msg, properties: props})
	})

	tc := traceCall{path: "/models", started: clk.Now(), limit: time.Second}
	gw.traceRequest(t.Context(), tc, http.MethodGet, "m1", nil)
	gw.traceResponse(t.Context(), tc, &http.Response{StatusCode: http.StatusOK, Header: http.Header{}}, nil)
	if len(entries) != 2 {
		t.Fatalf("entries = %d, want 2 (no debug body entries for empty bodies)", len(entries))
	}
	if entries[1].properties["elapsed_ms"] != int64(42) {
		t.Errorf("elapsed_ms = %v, want 42", entries[1].properties["elapsed_ms"])
	}

	// readRequestBody error paths.
	reqNil := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "http://localhost", nil)
	reqNil.GetBody = nil
	if got := readRequestBody(reqNil); got != nil {
		t.Errorf("nil GetBody = %v, want nil", got)
	}
	reqGetErr := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "http://localhost", nil)
	reqGetErr.GetBody = func() (io.ReadCloser, error) { return nil, errors.New("getbody err") }
	if got := readRequestBody(reqGetErr); got != nil {
		t.Errorf("GetBody error = %v, want nil", got)
	}
	reqReadErr := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "http://localhost", nil)
	reqReadErr.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(errReader{err: errors.New("read err")}), nil }
	if got := readRequestBody(reqReadErr); got != nil {
		t.Errorf("ReadAll error = %v, want nil", got)
	}

	// controlDial invalid target and missing context key.
	if err := controlDial(t.Context(), "tcp", "not-an-ip", nil); !address.IsError(err) {
		t.Errorf("controlDial(invalid) = %v, want address.Error", err)
	}
	if err := controlDial(t.Context(), "tcp", "93.184.216.34:443", nil); err != nil {
		t.Errorf("controlDial(missing key, public IP) = %v, want nil", err)
	}
}

// endlessLine is a body that sends one line without its end, until budget bytes have been read from it.
type endlessLine struct {
	prefix string
	budget int
	served int
}

var errReadPastBudget = errors.New("the reader read the whole overlong line")

func (r *endlessLine) Read(p []byte) (int, error) {
	if r.served >= r.budget {
		return 0, errReadPastBudget
	}
	n := min(len(p), r.budget-r.served)
	for i := range n {
		p[i] = 'x'
	}
	if r.served == 0 {
		copy(p[:n], r.prefix)
	}
	r.served += n
	return n, nil
}

func TestStreamFailsOnAnOverlongLine(t *testing.T) {
	body := &endlessLine{prefix: "data: ", budget: 2 * maxResponseBytes}

	_, err := readChatStream(t.Context(), bufio.NewReader(body), time.Minute, func(*llm.ChatFrame) error { return nil })

	if body.served >= body.budget || err == nil || errors.Is(err, errReadPastBudget) {
		t.Fatalf("the stream read %d bytes of one line and returned %v, want a failure before %d bytes", body.served, err, body.budget)
	}
}
