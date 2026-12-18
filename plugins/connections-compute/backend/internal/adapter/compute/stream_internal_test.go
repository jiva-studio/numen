package compute

import (
	"bufio"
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
