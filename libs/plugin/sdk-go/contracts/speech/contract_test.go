package speech_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm/llmtest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/speech"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/speech/speechtest"
)

// dictater answers "buy tomato" as an interim frame and then "Buy tomatoes." as a final one, and keeps the request.
// err fails the call after the interim frame.
type dictater struct {
	request *speech.DictateRequest
	err     error
}

func (d *dictater) Dictate(_ context.Context, _ connection.Call, request *speech.DictateRequest, send func(*speech.DictateFrame) error) error {
	d.request = request
	if err := send(&speech.DictateFrame{Text: "buy tomato"}); err != nil {
		return err
	}
	if d.err != nil {
		return d.err
	}
	return send(&speech.DictateFrame{Text: "Buy tomatoes.", IsFinal: true})
}

func newCaller(heard *dictater) connection.Caller {
	return llmtest.NewCaller(speech.Provide(nil, heard), connection.Call{ConnectionID: "compute", Type: "numen-compute"})
}

func TestDictateSendsTheFramesInOrder(t *testing.T) {
	heard := &dictater{}

	frames, err := speechtest.Dictate(t.Context(), newCaller(heard), &speech.DictateRequest{SourceId: "kitchen", Language: "en"})

	if err != nil {
		t.Fatal(err)
	}
	if len(frames) != 2 || frames[0].GetText() != "buy tomato" || frames[0].GetIsFinal() ||
		frames[1].GetText() != "Buy tomatoes." || !frames[1].GetIsFinal() {
		t.Fatalf("frames = %v", frames)
	}
	if heard.request.GetSourceId() != "kitchen" || heard.request.GetLanguage() != "en" {
		t.Fatalf("the provider got %v", heard.request)
	}
}

func TestAFailureAfterAFrameEndsTheCallWithIt(t *testing.T) {
	heard := &dictater{err: connection.NewTryNextError(connection.ReasonRateLimited, 0)}

	frames, err := speechtest.Dictate(t.Context(), newCaller(heard), &speech.DictateRequest{SourceId: "kitchen"})

	if len(frames) != 1 {
		t.Fatalf("frames = %v, want the interim one", frames)
	}
	var failed *connection.AllFailedError
	if !errors.As(err, &failed) || failed.Failures[0].Code != connection.ReasonRateLimited {
		t.Fatalf("err = %v, want rate limited", err)
	}
}

func TestAPayloadThatIsNoRequestIsStopped(t *testing.T) {
	heard := &dictater{}

	frames, err := newCaller(heard).Call(t.Context(), speech.OperationDictate, []byte{0xff, 0xff}, connection.PriorityInteractive)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := frames.Close(); err != nil {
			t.Error(err)
		}
	})
	for frames.Next() {
		t.Fatal("a frame came for a payload that is no request")
	}

	if _, isStopped := errors.AsType[*connection.StoppedError](frames.Err()); !isStopped {
		t.Fatalf("err = %v, want a stop", frames.Err())
	}
	if heard.request != nil {
		t.Fatal("the provider was asked")
	}
}
