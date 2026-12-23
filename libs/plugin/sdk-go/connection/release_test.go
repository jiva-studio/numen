package connection

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/process/processtest"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

const operationChat = "llm.chat"

func newReleasingClient(t *testing.T, provider Provider) (numenv1connect.ProviderServiceClient, *processtest.Host) {
	t.Helper()
	host := processtest.NewHost(t)
	mux := http.NewServeMux()
	mux.Handle(NewHandler(provider, host.NewClient(t)))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return numenv1connect.NewProviderServiceClient(server.Client(), server.URL), host
}

func detectOneConnection(context.Context, Call) ([]DetectedConnection, error) {
	return []DetectedConnection{{Name: "Atlas", Fields: map[string]string{"model": "atlas-1"}}}, nil
}

func listOneOption(context.Context, Call, OptionsQuery) (ListedOptions, error) {
	return ListedOptions{Options: []Option{{Value: "atlas-1", Title: "Atlas 1"}}}, nil
}

func answerAtOnce(context.Context, Call, []byte, func([]byte) error) ([]byte, error) {
	return []byte("answer"), nil
}

func callOperation(t *testing.T, client numenv1connect.ProviderServiceClient, operation string, payload []byte) served {
	t.Helper()
	request := newCallRequest(operation)
	request.Msg.Payload = payload
	got, err := readCallResponse(t, client, request)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestADetectionAnswerReleasesTheProcess(t *testing.T) {
	client, host := newReleasingClient(t, Provider{OperationDetected: ServeDetected(detectOneConnection)})

	if got := callOperation(t, client, OperationDetected, nil); !got.isDone {
		t.Fatalf("call = %+v, want done", got)
	}

	if releases := host.CountReleases(); releases != 1 {
		t.Errorf("releases = %d, want 1", releases)
	}
}

func TestAnOptionListReleasesTheProcess(t *testing.T) {
	client, host := newReleasingClient(t, Provider{"llm.models": ServeOptions(listOneOption)})
	payload, err := proto.Marshal(&v1.OptionsRequest{Operations: []string{operationChat}})
	if err != nil {
		t.Fatal(err)
	}

	if got := callOperation(t, client, "llm.models", payload); !got.isDone {
		t.Fatalf("call = %+v, want done", got)
	}

	if releases := host.CountReleases(); releases != 1 {
		t.Errorf("releases = %d, want 1", releases)
	}
}

func TestAnOperationThatIsNoLookupKeepsTheProcess(t *testing.T) {
	client, host := newReleasingClient(t, Provider{operationChat: answerAtOnce})

	callOperation(t, client, operationChat, nil)

	if releases := host.CountReleases(); releases != 0 {
		t.Errorf("releases = %d, want none", releases)
	}
}

func TestAFailedDetectionKeepsTheProcess(t *testing.T) {
	client, host := newReleasingClient(t, Provider{OperationDetected: ServeDetected(func(context.Context, Call) ([]DetectedConnection, error) {
		return nil, NewStopError(ReasonUnavailable)
	})})

	callOperation(t, client, OperationDetected, nil)

	if releases := host.CountReleases(); releases != 0 {
		t.Errorf("releases = %d, want none", releases)
	}
}

func TestALookupDuringAnOpenCallKeepsTheProcess(t *testing.T) {
	isStarted, finish := make(chan struct{}), make(chan struct{})
	client, host := newReleasingClient(t, Provider{
		OperationDetected: ServeDetected(detectOneConnection),
		operationChat: func(context.Context, Call, []byte, func([]byte) error) ([]byte, error) {
			close(isStarted)
			<-finish
			return []byte("answer"), nil
		},
	})
	chatDone := make(chan error)
	go func() {
		_, err := readCallResponse(t, client, newCallRequest(operationChat))
		chatDone <- err
	}()
	<-isStarted

	callOperation(t, client, OperationDetected, nil)
	close(finish)
	if err := <-chatDone; err != nil {
		t.Fatal(err)
	}

	if releases := host.CountReleases(); releases != 0 {
		t.Errorf("releases = %d, want none while a chat was open", releases)
	}
}

func TestALookupAfterAnotherOperationKeepsTheProcess(t *testing.T) {
	client, host := newReleasingClient(t, Provider{"llm.models": ServeOptions(listOneOption), operationChat: answerAtOnce})
	payload, err := proto.Marshal(&v1.OptionsRequest{Operations: []string{operationChat}})
	if err != nil {
		t.Fatal(err)
	}

	callOperation(t, client, operationChat, nil)
	callOperation(t, client, "llm.models", payload)

	if releases := host.CountReleases(); releases != 0 {
		t.Errorf("releases = %d, want none after the process served a chat", releases)
	}
}

func TestAFailedLookupDoesNotKeepTheProcessFromTheNextRelease(t *testing.T) {
	isFailing := true
	client, host := newReleasingClient(t, Provider{OperationDetected: ServeDetected(func(ctx context.Context, call Call) ([]DetectedConnection, error) {
		if isFailing {
			return nil, NewStopError(ReasonUnavailable)
		}
		return detectOneConnection(ctx, call)
	})})

	callOperation(t, client, OperationDetected, nil)
	isFailing = false
	callOperation(t, client, OperationDetected, nil)

	if releases := host.CountReleases(); releases != 1 {
		t.Errorf("releases = %d, want 1 after the detection that answered", releases)
	}
}

// The host tells the release of a lookup from a call on its way by the lease of the lookup, which it returns once it
// has the answer.
func TestALookupReleasesTheProcessBeforeItsAnswerIsSent(t *testing.T) {
	host := processtest.NewHost(t)
	mux := http.NewServeMux()
	mux.Handle(NewHandler(Provider{OperationDetected: ServeDetected(detectOneConnection)}, host.NewClient(t)))
	releasesAtAnswer := -1
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mux.ServeHTTP(&firstWriteObserver{ResponseWriter: w, observe: func() { releasesAtAnswer = host.CountReleases() }}, r)
	}))
	t.Cleanup(server.Close)

	callOperation(t, numenv1connect.NewProviderServiceClient(server.Client(), server.URL), OperationDetected, nil)

	if releasesAtAnswer != 1 {
		t.Errorf("releases when the answer was sent = %d, want 1", releasesAtAnswer)
	}
}

// firstWriteObserver calls observe before the first byte of a response is written.
type firstWriteObserver struct {
	http.ResponseWriter
	observe func()
}

func (w *firstWriteObserver) Write(data []byte) (int, error) {
	if w.observe != nil {
		w.observe()
		w.observe = nil
	}
	return w.ResponseWriter.Write(data)
}

func (w *firstWriteObserver) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *firstWriteObserver) Flush() {
	if flusher, ok := w.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}
