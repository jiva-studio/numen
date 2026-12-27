package compute

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
	"testing/synctest"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm"
)

// readWait is the silence a stream of these tests may keep; a test that waits for the silence uses silentWait.
const (
	readWait   = 10 * time.Second
	silentWait = 50 * time.Millisecond
)

var errWindowClosed = errors.New("the chat window was closed")

// frames are the frames a chat window got, as "text:<delta>" and "call:<id>|<name>|<arguments>".
type frames []string

func (f *frames) take(frame *llm.ChatFrame) error {
	if call := frame.GetToolCall(); call != nil {
		*f = append(*f, "call:"+call.GetId()+"|"+call.GetName()+"|"+call.GetArgumentsJson())
		return nil
	}
	*f = append(*f, "text:"+frame.GetTextDelta())
	return nil
}

func readStream(t *testing.T, body string) (got frames, finish *llm.ChatFinish, err error) {
	t.Helper()
	// The clock of the bubble stands still while the body is read, however long that takes.
	synctest.Test(t, func(t *testing.T) {
		finish, err = readChatStream(t.Context(), bufio.NewReader(strings.NewReader(body)), readWait, got.take)
	})
	return got, finish, err
}

func event(data string) string { return "data: " + data + "\n\n" }

func textEvent(text string) string {
	return event(fmt.Sprintf(`{"choices":[{"delta":{"content":%q}}]}`, text))
}

func finishEvent(reason string) string {
	return event(fmt.Sprintf(`{"choices":[{"delta":{},"finish_reason":%q}]}`, reason))
}

func toolPieceEvent(index int, id, name, arguments string) string {
	return event(fmt.Sprintf(`{"choices":[{"delta":{"tool_calls":[{"index":%d,"id":%q,"function":{"name":%q,"arguments":%q}}]}}]}`, index, id, name, arguments))
}

func assertTurn(t *testing.T, got frames, finish *llm.ChatFinish, err error, want frames, reason llm.FinishReason) {
	t.Helper()
	if err != nil {
		t.Fatalf("err = %v, want the turn", err)
	}
	if !slices.Equal(got, want) {
		t.Errorf("frames = %q, want %q", got, want)
	}
	if finish.GetReason() != reason {
		t.Errorf("reason = %v, want %v", finish.GetReason(), reason)
	}
}

func isInvalidStream(err error) bool {
	failure, ok := errors.AsType[*streamError](err)
	return ok && errors.Is(failure.err, errInvalidStream) && failure.Error() == errInvalidStream.Error()
}

func TestTheTextOfAStreamIsSentDeltaByDeltaAndTheTurnStops(t *testing.T) {
	got, finish, err := readStream(t, textEvent("Low ")+textEvent("tide")+finishEvent("stop")+event("[DONE]"))

	assertTurn(t, got, finish, err, frames{"text:Low ", "text:tide"}, llm.FinishReason_FINISH_REASON_STOP)
}

func TestAStreamEndedAtItsLengthHasTheReasonLength(t *testing.T) {
	got, finish, err := readStream(t, textEvent("Low tide at")+finishEvent("length"))

	assertTurn(t, got, finish, err, frames{"text:Low tide at"}, llm.FinishReason_FINISH_REASON_LENGTH)
}

func TestTheFinishReasonsToolCallsAndFunctionCallEndTheTurnForTools(t *testing.T) {
	for _, reason := range []string{"tool_calls", "function_call"} {
		_, finish, err := readStream(t, finishEvent(reason))

		if err != nil || finish.GetReason() != llm.FinishReason_FINISH_REASON_TOOL_CALLS {
			t.Errorf("%s: finish = %v, err = %v, want the reason tool calls", reason, finish, err)
		}
	}
}

func TestAToolCallIsSentWholeOnceItsPiecesArrived(t *testing.T) {
	body := toolPieceEvent(0, "call-1", "note_read", `{"path":`) + toolPieceEvent(0, "", "", `"Lectures/tide.md"}`) + finishEvent("tool_calls")

	got, finish, err := readStream(t, body)

	assertTurn(t, got, finish, err, frames{`call:call-1|note_read|{"path":"Lectures/tide.md"}`}, llm.FinishReason_FINISH_REASON_TOOL_CALLS)
}

func TestAToolCallHasTheIDAndNameOfItsFirstPiece(t *testing.T) {
	body := toolPieceEvent(0, "call-1", "note_read", `{}`) + toolPieceEvent(0, "call-9", "note_write", ``) + finishEvent("tool_calls")

	got, finish, err := readStream(t, body)

	assertTurn(t, got, finish, err, frames{`call:call-1|note_read|{}`}, llm.FinishReason_FINISH_REASON_TOOL_CALLS)
}

func TestAToolCallEndsTheTurnForToolsEvenWithTheFinishReasonStop(t *testing.T) {
	got, finish, err := readStream(t, toolPieceEvent(0, "call-1", "note_read", `{"path":"tide.md"}`)+finishEvent("stop"))

	assertTurn(t, got, finish, err, frames{`call:call-1|note_read|{"path":"tide.md"}`}, llm.FinishReason_FINISH_REASON_TOOL_CALLS)
}

func TestAToolCallWithoutArgumentsGetsAnEmptyObject(t *testing.T) {
	got, finish, err := readStream(t, toolPieceEvent(0, "call-1", "vault_list", "  ")+finishEvent("tool_calls"))

	assertTurn(t, got, finish, err, frames{`call:call-1|vault_list|{}`}, llm.FinishReason_FINISH_REASON_TOOL_CALLS)
}

func TestAToolCallWithAnIDOrANameIsSentAndAnEmptySlotIsSkipped(t *testing.T) {
	body := toolPieceEvent(1, "call-2", "", `{}`) + toolPieceEvent(2, "", "note_read", `{}`) + finishEvent("tool_calls")

	got, finish, err := readStream(t, body)

	assertTurn(t, got, finish, err, frames{`call:call-2||{}`, `call:|note_read|{}`}, llm.FinishReason_FINISH_REASON_TOOL_CALLS)
}

func TestAStreamOfOnlyAnEmptySlotEndsTheTurnWithStop(t *testing.T) {
	got, finish, err := readStream(t, toolPieceEvent(0, "", "", "")+finishEvent("stop"))

	assertTurn(t, got, finish, err, nil, llm.FinishReason_FINISH_REASON_STOP)
}

func TestAToolCallAtTheLastIndexIsReadAndOnePastItMakesTheStreamInvalid(t *testing.T) {
	got, finish, err := readStream(t, toolPieceEvent(127, "call-128", "note_read", `{}`)+finishEvent("tool_calls"))

	assertTurn(t, got, finish, err, frames{`call:call-128|note_read|{}`}, llm.FinishReason_FINISH_REASON_TOOL_CALLS)
	for _, index := range []int{128, -1} {
		if _, _, err := readStream(t, toolPieceEvent(index, "call-1", "note_read", `{}`)+finishEvent("tool_calls")); !isInvalidStream(err) {
			t.Errorf("index %d: err = %v, want an invalid stream", index, err)
		}
	}
}

func TestAFailureInTheStreamEndsTheTurn(t *testing.T) {
	for failure, want := range map[string]string{
		`{"message":"the model is overloaded"}`: errStreamFailure.Error() + ": the model is overloaded",
		`{"code":502,"message":"Provider returned error","metadata":{"provider_name":"Google AI Studio","raw":"Function call is missing a thought_signature"}}`: errStreamFailure.Error() +
			`: 502 Provider returned error Google AI Studio "Function call is missing a thought_signature"`,
		`{}`: errStreamFailure.Error(),
		`0`:  errStreamFailure.Error(),
	} {
		_, _, err := readStream(t, textEvent("Low ")+event(`{"error":`+failure+`}`)+finishEvent("stop"))

		reported, ok := errors.AsType[*streamError](err)
		if !ok || !errors.Is(reported.err, errStreamFailure) || reported.Error() != want {
			t.Errorf("error %s: err = %v, want %q", failure, err, want)
		}
	}
}

func TestAFailureInTheStreamCarriesAtMost500BytesOfEachText(t *testing.T) {
	long := strings.Repeat("é", 300)

	_, _, err := readStream(t, event(`{"error":{"message":"`+long+`"}}`))

	if want := errStreamFailure.Error() + ": " + strings.Repeat("é", 250) + "…"; err == nil || err.Error() != want {
		t.Errorf("err = %v, want the message cut to 500 bytes", err)
	}
}

func TestAChunkWithANullErrorOrNoChoicesIsRead(t *testing.T) {
	body := event(`{"choices":[{"delta":{"content":"Low "}}],"error":null}`) + event(`{"choices":[]}`) + textEvent("tide") + finishEvent("stop")

	got, finish, err := readStream(t, body)

	assertTurn(t, got, finish, err, frames{"text:Low ", "text:tide"}, llm.FinishReason_FINISH_REASON_STOP)
}

func TestAnEventThatIsNoJSONEndsTheTurn(t *testing.T) {
	_, finish, err := readStream(t, textEvent("Low ")+event(`{"choices":`)+finishEvent("stop"))

	if err == nil || finish != nil {
		t.Errorf("finish = %v, err = %v, want the error of the event", finish, err)
	}
}

func TestTheLinesOfOneEventAreJoinedWithALineFeed(t *testing.T) {
	joined := "data: {\"choices\":\ndata: [{\"delta\":{\"content\":\"tide\"},\"finish_reason\":\"stop\"}]}\n\n"

	got, finish, err := readStream(t, joined)

	assertTurn(t, got, finish, err, frames{"text:tide"}, llm.FinishReason_FINISH_REASON_STOP)
	cut := "data: {\"choices\":[{\"delta\":{\"content\":\"ti\ndata: de\"},\"finish_reason\":\"stop\"}]}\n\n"
	if _, _, err := readStream(t, cut); err == nil {
		t.Error("a string cut across two lines was read as one string, want the lines joined with a line feed")
	}
}

func TestTheEndMarkerBeforeAnyFinishMeansTheStreamEnded(t *testing.T) {
	_, _, err := readStream(t, textEvent("Low ")+event("[DONE]")+finishEvent("stop"))

	if !errors.Is(err, errStreamEnded) {
		t.Errorf("err = %v, want the stream ended", err)
	}
}

func TestAStreamThatEndsWithoutAFinishMeansTheStreamEnded(t *testing.T) {
	for name, body := range map[string]string{"text only": textEvent("Low tide"), "no body": "", "blank lines": "\n \n"} {
		if _, _, err := readStream(t, body); !errors.Is(err, errStreamEnded) {
			t.Errorf("%s: err = %v, want the stream ended", name, err)
		}
	}
}

func TestAFinishOnTheLastLineWithoutALineFeedEndsTheTurn(t *testing.T) {
	got, finish, err := readStream(t, textEvent("Low tide")+`data: {"choices":[{"delta":{},"finish_reason":"stop"}]}`)

	assertTurn(t, got, finish, err, frames{"text:Low tide"}, llm.FinishReason_FINISH_REASON_STOP)
}

func TestAFailedReadOfTheStreamIsReturned(t *testing.T) {
	errCut := errors.New("the connection was cut")
	reader, writer := io.Pipe()
	go func() {
		if _, err := io.WriteString(writer, textEvent("Low ")); err != nil {
			return
		}
		if err := writer.CloseWithError(errCut); err != nil {
			return
		}
	}()

	_, err := readChatStream(t.Context(), bufio.NewReader(reader), readWait, (&frames{}).take)

	if !errors.Is(err, errCut) {
		t.Errorf("err = %v, want the failed read", err)
	}
}

func TestAWindowThatStopsTakingFramesEndsTheTurnWithASendError(t *testing.T) {
	cases := map[string]struct {
		body   string
		isText bool
	}{
		"a text delta":       {body: textEvent("Low ") + finishEvent("stop"), isText: true},
		"a tool call":        {body: toolPieceEvent(0, "call-1", "note_read", `{}`) + finishEvent("tool_calls"), isText: false},
		"a whole reply text": {body: `{"choices":[{"message":{"content":"Low tide"},"finish_reason":"stop"}]}`, isText: true},
	}
	for name, one := range cases {
		send := func(frame *llm.ChatFrame) error {
			if (frame.GetToolCall() == nil) == one.isText {
				return errWindowClosed
			}
			return nil
		}

		_, err := readChatStream(t.Context(), bufio.NewReader(strings.NewReader(one.body)), readWait, send)

		failed, ok := errors.AsType[*sendError](err)
		if !ok || !errors.Is(failed.err, errWindowClosed) || failed.Error() != errWindowClosed.Error() {
			t.Errorf("%s: err = %v, want the failed send", name, err)
		}
	}
}

func TestAReplySentWholeIsReadAsOneTurn(t *testing.T) {
	body := " \t\r\n" + `{"choices":[{"message":{"content":"Low tide","tool_calls":[{"id":"call-1","function":{"name":"note_read","arguments":"{}"}}]},"finish_reason":"tool_calls"}]}`

	got, finish, err := readStream(t, body)

	assertTurn(t, got, finish, err, frames{"text:Low tide", "call:call-1|note_read|{}"}, llm.FinishReason_FINISH_REASON_TOOL_CALLS)
}

func TestAReplySentWholeWithoutAFinishMeansTheStreamEnded(t *testing.T) {
	_, _, err := readStream(t, `{"choices":[{"message":{"content":"Low tide"}}]}`)

	if !errors.Is(err, errStreamEnded) {
		t.Errorf("err = %v, want the stream ended", err)
	}
}

func TestAReplySentWholeThatIsNoJSONOrFailsToReadEndsTheTurn(t *testing.T) {
	errCut := errors.New("the connection was cut")
	if _, _, err := readStream(t, `{"choices":[`); err == nil || errors.Is(err, errStreamEnded) {
		t.Errorf("a cut reply gave %v, want the error of its JSON", err)
	}
	reader := io.MultiReader(strings.NewReader(`{"choices":[`), iotest.ErrReader(errCut))

	_, err := readChatStream(t.Context(), bufio.NewReader(reader), readWait, (&frames{}).take)

	if !errors.Is(err, errCut) {
		t.Errorf("err = %v, want the failed read", err)
	}
}

func wholeToolCalls(count int) string {
	calls := make([]string, count)
	for i := range calls {
		calls[i] = fmt.Sprintf(`{"id":"call-%d","function":{"name":"note_read","arguments":"{}"}}`, i+1)
	}
	return `{"choices":[{"message":{"tool_calls":[` + strings.Join(calls, ",") + `]},"finish_reason":"tool_calls"}]}`
}

func TestAReplySentWholeReads128ToolCallsAndNoMore(t *testing.T) {
	got, finish, err := readStream(t, wholeToolCalls(128))

	if err != nil || len(got) != 128 || finish.GetReason() != llm.FinishReason_FINISH_REASON_TOOL_CALLS {
		t.Fatalf("frames = %d, finish = %v, err = %v, want 128 tool calls", len(got), finish, err)
	}
	if _, _, err := readStream(t, wholeToolCalls(129)); !isInvalidStream(err) {
		t.Errorf("129 tool calls gave %v, want an invalid stream", err)
	}
}

func TestAStreamThatGoesSilentAfterItsFirstLineEndsAsSilent(t *testing.T) {
	reader, writer := io.Pipe()
	t.Cleanup(func() {
		if err := writer.Close(); err != nil {
			t.Error(err)
		}
	})
	go func() {
		if _, err := io.WriteString(writer, textEvent("Low ")); err != nil {
			return
		}
	}()

	_, err := readChatStream(t.Context(), bufio.NewReader(reader), silentWait, (&frames{}).take)

	if !errors.Is(err, errSilent) {
		t.Errorf("err = %v, want the silence of the server", err)
	}
}

func TestAServerThatSendsNothingEndsAsSilent(t *testing.T) {
	reader, writer := io.Pipe()
	t.Cleanup(func() {
		if err := writer.Close(); err != nil {
			t.Error(err)
		}
	})

	finish, err := readChatStream(t.Context(), bufio.NewReader(reader), silentWait, (&frames{}).take)

	if !errors.Is(err, errSilent) || finish != nil {
		t.Errorf("finish = %v, err = %v, want the silence of the server", finish, err)
	}
}

func TestACanceledTurnEndsWithTheCancelBeforeAndAfterTheFirstByte(t *testing.T) {
	for name, first := range map[string]string{"before the first byte": "", "after the first line": textEvent("Low ")} {
		reader, writer := io.Pipe()
		ctx, cancel := context.WithCancel(t.Context())
		go func() {
			if first != "" {
				if _, err := io.WriteString(writer, first); err != nil {
					return
				}
			}
			cancel()
		}()

		_, err := readChatStream(ctx, bufio.NewReader(reader), readWait, (&frames{}).take)

		if !errors.Is(err, context.Canceled) {
			t.Errorf("%s: err = %v, want the cancel", name, err)
		}
		if err := writer.Close(); err != nil {
			t.Error(err)
		}
	}
}

func padJSONToLength(t *testing.T, chunk string, length int) string {
	t.Helper()
	pad := length - len(chunk)
	if pad < 0 {
		t.Fatalf("the chunk has %d bytes, more than %d", len(chunk), length)
	}
	return chunk[:len(chunk)-1] + strings.Repeat(" ", pad) + "}"
}

const wholeChunk = `{"choices":[{"message":{"content":"Low tide"},"finish_reason":"stop"}]}`

func TestAReplySentWholeOfTheLimitIsReadAndOneByteMoreIsInvalid(t *testing.T) {
	got, finish, err := readStream(t, padJSONToLength(t, wholeChunk, maxResponseBytes))

	assertTurn(t, got, finish, err, frames{"text:Low tide"}, llm.FinishReason_FINISH_REASON_STOP)
	if _, _, err := readStream(t, padJSONToLength(t, wholeChunk, maxResponseBytes)+" "); !isInvalidStream(err) {
		t.Errorf("a reply of the limit and one byte gave %v, want an invalid stream", err)
	}
}

const streamChunkStop = `{"choices":[{"delta":{"content":"tide"},"finish_reason":"stop"}]}`

func TestALineOfTheLimitIsReadAndOneByteMoreIsInvalid(t *testing.T) {
	line := func(length int) string {
		return "data: " + padJSONToLength(t, streamChunkStop, length-len("data: \n")) + "\n\n"
	}

	got, finish, err := readStream(t, line(maxResponseBytes))

	assertTurn(t, got, finish, err, frames{"text:tide"}, llm.FinishReason_FINISH_REASON_STOP)
	if _, _, err := readStream(t, line(maxResponseBytes+1)); !isInvalidStream(err) {
		t.Errorf("a line of the limit and one byte gave %v, want an invalid stream", err)
	}
}

func TestAnEventOfTheLimitIsReadAndOneByteMoreIsInvalid(t *testing.T) {
	event := func(length int) string {
		spaces := length - len(streamChunkStop) - 1
		return "data: " + streamChunkStop + "\ndata: " + strings.Repeat(" ", spaces) + "\n\n"
	}

	got, finish, err := readStream(t, event(maxResponseBytes))

	assertTurn(t, got, finish, err, frames{"text:tide"}, llm.FinishReason_FINISH_REASON_STOP)
	if _, _, err := readStream(t, event(maxResponseBytes+1)); !isInvalidStream(err) {
		t.Errorf("an event of the limit and one byte gave %v, want an invalid stream", err)
	}
}

func TestTheArgumentsOfAllToolCallsMayReachTheLimitAndNotPassIt(t *testing.T) {
	half := maxResponseBytes / 2
	arguments := func(length int) string { return strings.Repeat("a", length) }

	got, finish, err := readStream(t, toolPieceEvent(0, "call-1", "note_write", arguments(half))+
		toolPieceEvent(0, "", "", arguments(maxResponseBytes-half))+finishEvent("tool_calls"))

	if err != nil || len(got) != 1 || len(got[0]) != len("call:call-1|note_write|")+maxResponseBytes || finish.GetReason() != llm.FinishReason_FINISH_REASON_TOOL_CALLS {
		t.Fatalf("frames = %d, finish = %v, err = %v, want one tool call with arguments of the limit", len(got), finish, err)
	}
	over := toolPieceEvent(0, "call-1", "note_write", arguments(half)) + toolPieceEvent(1, "call-2", "note_write", arguments(maxResponseBytes-half+1)) + finishEvent("tool_calls")
	if _, _, err := readStream(t, over); !isInvalidStream(err) {
		t.Errorf("arguments of the limit and one byte gave %v, want an invalid stream", err)
	}
}
