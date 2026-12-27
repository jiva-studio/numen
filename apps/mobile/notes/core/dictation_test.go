package core_test

import (
	"bytes"
	"context"
	"testing"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/speech"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/fakecompute"
)

func TestStreamPhoneDictationThroughCompute(t *testing.T) {
	stand := startComputeStandIn(t)
	stand.compute.SetTranscripts(
		fakecompute.Transcript{Text: "tomato"},
		fakecompute.Transcript{Text: "tomatoes", IsFinal: true},
	)
	p, client := startPhoneOnCompute(t, stand)
	audio := p.core.GetAudio()
	id := openAudio(t, p.core)
	t.Cleanup(func() { audio.Close(id) })

	samples := []byte{0x10, 0x00, 0x20, 0x00}
	if isWritten, err := audio.Write(id, samples); !isWritten || err != nil {
		t.Fatalf("writing the microphone samples = %t, %v", isWritten, err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	stream := openDictation(ctx, t, client, id)

	expectDictationFrame(t, stream, "tomato", false)
	audio.Close(id)
	expectDictationFrame(t, stream, "tomatoes", true)
	if !receiveFrame(stream) {
		t.Fatalf("dictation ended before its completion frame: %v", stream.Err())
	}
	if done := stream.Msg(); done.GetFailure() != nil {
		t.Fatalf("dictation failed: %v", done.GetFailure())
	}
	if receiveFrame(stream) || stream.Err() != nil {
		t.Fatalf("dictation did not close cleanly: %v", stream.Err())
	}

	listened := stand.compute.ListListenStreams()
	if len(listened) != 1 || !bytes.Equal(listened[0].Audio, samples) {
		t.Fatalf("Compute received %v, want the microphone samples once", listened)
	}
}

func TestTheMicrophoneStopsNormallyWhenDictationReachesTheLimit(t *testing.T) {
	stand := startComputeStandIn(t)
	stand.compute.SetLimitCode(fakecompute.LimitReached)
	p, client := startPhoneOnCompute(t, stand)
	audio := p.core.GetAudio()
	id := openAudio(t, p.core)
	t.Cleanup(func() { audio.Discard(id) })
	samples := []byte{0x10, 0x00}
	if isWritten, err := audio.Write(id, samples); !isWritten || err != nil {
		t.Fatalf("writing the microphone samples = %t, %v", isWritten, err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	stream := openDictation(ctx, t, client, id)
	if !receiveFrame(stream) || stream.Msg().GetFailure() == nil {
		t.Fatalf("dictation answered %v, %v, want a limit failure", stream.Msg(), stream.Err())
	}
	failure := stream.Msg().GetFailure()
	if rows := failure.GetFailures(); len(rows) != 1 || rows[0].GetCode() != v1.FailureReason_FAILURE_REASON_RATE_LIMITED {
		t.Fatalf("dictation failure = %v, want the rate limit", failure)
	}
	expectMonthlyLimit(ctx, t, p)
	if isWritten, err := audio.Write(id, samples); isWritten || err != nil {
		t.Errorf("writing after the dictation ended = %t, %v, want false without error", isWritten, err)
	}
}

func openDictation(ctx context.Context, t *testing.T, client numenv1connect.ConnectionCallServiceClient, id string) *connect.ServerStreamForClient[v1.ConnectionCallServiceCallResponse] {
	t.Helper()
	payload, err := proto.Marshal(&speech.DictateRequest{SourceId: id})
	if err != nil {
		t.Fatal(err)
	}
	stream, err := client.Call(ctx, connect.NewRequest(&v1.ConnectionCallServiceCallRequest{
		PluginId: "app", Operation: speech.OperationDictate, Payload: payload,
		Priority: v1.Priority_PRIORITY_INTERACTIVE, AudioSourceId: id,
	}))
	if err != nil {
		t.Fatal(err)
	}

	return stream
}

func receiveFrame(stream *connect.ServerStreamForClient[v1.ConnectionCallServiceCallResponse]) bool {
	for stream.Receive() {
		// A message without a frame is the keepalive the core sends in each second a call is silent.
		if stream.Msg().GetFrame() != nil {
			return true
		}
	}

	return false
}

func expectDictationFrame(t *testing.T, stream *connect.ServerStreamForClient[v1.ConnectionCallServiceCallResponse], text string, isFinal bool) {
	t.Helper()
	if !receiveFrame(stream) {
		t.Fatalf("dictation ended before %q: %v", text, stream.Err())
	}
	answer := stream.Msg()
	frame := &speech.DictateFrame{}
	if err := proto.Unmarshal(answer.GetData(), frame); err != nil {
		t.Fatal(err)
	}
	if frame.GetText() != text || frame.GetIsFinal() != isFinal {
		t.Fatalf("dictation frame = %v, want %q (final=%t)", answer, text, isFinal)
	}
}
