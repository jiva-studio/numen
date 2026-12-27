package openaiapi

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm"
)

type errReader struct {
	err error
}

func (r errReader) Read([]byte) (int, error) {
	return 0, r.err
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

func TestAWholeReplyIsReadUpToSixtyFourMiB(t *testing.T) {
	const limit = 67108864
	const start, end = `{"choices":[{"message":{"content":"`, `"},"finish_reason":"stop"}]}`
	reply := start + strings.Repeat("x", limit-len(start)-len(end)) + end
	send := func(*llm.ChatFrame) error { return nil }

	if _, err := readWholeReply(bufio.NewReader(strings.NewReader(reply)), &chatReader{send: send}); err != nil {
		t.Errorf("a reply of the limit: err = %v", err)
	}
	if _, err := readWholeReply(bufio.NewReader(strings.NewReader(reply+" ")), &chatReader{send: send}); err == nil {
		t.Error("a reply over the limit was read")
	}
}
