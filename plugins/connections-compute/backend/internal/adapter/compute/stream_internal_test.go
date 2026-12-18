package compute

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm"
)

func TestAReplySentWholeThatStallsEndsAsSilent(t *testing.T) {
	reader, writer := io.Pipe()
	t.Cleanup(func() {
		if err := writer.Close(); err != nil {
			t.Error(err)
		}
	})
	go func() {
		if _, err := writer.Write([]byte(`{"choices":[`)); err != nil {
			return
		}
	}()

	_, err := readChatStream(t.Context(), bufio.NewReader(reader), 50*time.Millisecond, func(*llm.ChatFrame) error { return nil })

	if !errors.Is(err, errSilent) {
		t.Errorf("err = %v, want the silence of the server", err)
	}
}

func TestABodyThatStallsIsReadUntilTheWaitAndNoLonger(t *testing.T) {
	stalled := make(chan struct{})
	t.Cleanup(func() { close(stalled) })

	answer := awaitRead(t.Context(), 50*time.Millisecond, func() error { <-stalled; return nil }, errSilent)

	if !errors.Is(answer, errSilent) {
		t.Errorf("answer = %v, want the silence of the server", answer)
	}
}

func TestAStreamThatRepeatsWholeToolCallsPastTheLimitIsInvalid(t *testing.T) {
	state := &chatReader{send: func(*llm.ChatFrame) error { return nil }, calls: nil, finish: "", reason: llm.FinishReason_FINISH_REASON_STOP, isDone: false}
	var call streamedMessage
	if err := json.Unmarshal([]byte(`{"tool_calls":[{"id":"call-1","function":{"name":"note_read"}}]}`), &call); err != nil {
		t.Fatal(err)
	}

	var err error
	for range maxStreamedCalls + 1 {
		if err = state.readMessage(&call); err != nil {
			break
		}
	}

	if _, ok := errors.AsType[*streamError](err); !ok {
		t.Errorf("err = %v, want an invalid stream", err)
	}
}
