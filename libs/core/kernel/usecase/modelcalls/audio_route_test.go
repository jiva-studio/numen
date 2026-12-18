package modelcalls_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/audiosession"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/audio"
	connectiondomain "github.com/jiva-studio/numen/libs/core/kernel/domain/connection"
	modelcalldomain "github.com/jiva-studio/numen/libs/core/kernel/domain/modelcall"

	"github.com/jiva-studio/numen/libs/core/kernel/usecase/modelcalls"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/modelcalls/modelcalltest"
)

const pcm = "audio/x-raw;format=S16LE;rate=16000;channels=1"

func newDictation(t *testing.T) (*modelcalltest.World, *modelcalls.Calls, *audiosession.Sessions) {
	t.Helper()
	w := modelcalltest.New()
	other := w.Add(t, modelcalltest.OtherServerTypeID, "Other", addressTwo, keyTwo)
	one := w.AddServer(t, "First", addressOne, keyOne)
	w.Rows.Set(consumerID, modelcalltest.CompleteOperation, modelcalltest.CreateRow(other, "model-two"), modelcalltest.CreateRow(one, "model-one"))
	sessions := audiosession.New()
	connections := modelcalls.Connections{Resolve: w.Resolve, ReadSecrets: w.ReadSecrets, Rows: w.Rows.ListRows, Audio: sessions}
	return w, modelcalls.NewCalls(connections, w.Source, w.Clock, w.Waits.Wait, w.Notices.ReportSetAside), sessions
}

func dictate(t *testing.T, calls *modelcalls.Calls, sourceID string) error {
	t.Helper()
	request := modelcalldomain.Request{
		Operation: modelcalltest.CompleteOperation, Payload: []byte("dictate"), Priority: modelcalldomain.PriorityInteractive,
		AudioSourceID: sourceID,
	}
	_, err := calls.Call(t.Context(), consumerID, request, func([]byte) error { return nil })
	return err
}

func TestEachRowACallRoutesTheAudioSessionToReadsTheWholeSound(t *testing.T) {
	w, calls, sessions := newDictation(t)
	id := sessions.Open(pcm)
	for _, chunk := range []string{"buy ", "tomatoes"} {
		if err := sessions.Write(id, []byte(chunk)); err != nil {
			t.Fatal(err)
		}
	}
	sessions.Close(id)
	var heard []string
	readAs := func(pluginID string) {
		var sound string
		if err := sessions.Read(t.Context(), pluginID, id, func(chunk audio.Chunk) error { sound += string(chunk.Data); return nil }); err != nil {
			t.Errorf("a read of %s: %v", pluginID, err)
		}
		heard = append(heard, sound)
	}
	w.Provider.Answer(addressTwo, func([]byte) ([]byte, error) {
		readAs(modelcalltest.OtherPluginID)
		return nil, tryNext(connectiondomain.FailureReasonRateLimited, 0)
	})
	w.Provider.Answer(addressOne, func([]byte) ([]byte, error) {
		readAs(modelcalltest.ProviderPluginID)
		return nil, nil
	})

	if err := dictate(t, calls, id); err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(heard, []string{"buy tomatoes", "buy tomatoes"}) {
		t.Fatalf("rows heard %q, want the whole sound each", heard)
	}
	if err := sessions.Route(id, modelcalltest.ProviderPluginID); !errors.Is(err, audio.ErrNoSession) {
		t.Fatalf("the session after the call: %v, want it dropped", err)
	}
}

func TestACallThatNamesASessionTheCoreDoesNotHoldIsStoppedBeforeAnyRow(t *testing.T) {
	w, calls, sessions := newDictation(t)
	id := sessions.Open(pcm)
	sessions.CloseAll()

	err := dictate(t, calls, id)

	var stopped *connectiondomain.StoppedError
	if !errors.As(err, &stopped) || stopped.Code != connectiondomain.FailureReasonInvalidRequest {
		t.Fatalf("err = %v, want an invalid request", err)
	}
	if got := w.Provider.Calls(); len(got) != 0 {
		t.Fatalf("calls = %v, want none", got)
	}
}
