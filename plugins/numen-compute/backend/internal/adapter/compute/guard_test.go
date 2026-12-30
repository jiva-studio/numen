package compute_test

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/permission"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/internal/adapter/compute"
)

// closedGate lets nothing through.
type closedGate struct{}

func (closedGate) Open() (<-chan struct{}, error) { return nil, permission.ErrNotAllowed }

// openGate lets everything through until its channel closes.
type openGate chan struct{}

func (g openGate) Open() (<-chan struct{}, error) { return g, nil }

func send(t *testing.T, client *http.Client, method, address string, onAnswer func()) (err error) {
	t.Helper()
	request, err := http.NewRequestWithContext(t.Context(), method, address, strings.NewReader("content"))
	if err != nil {
		t.Fatal(err)
	}
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := response.Body.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	}()
	onAnswer()
	_, err = io.ReadAll(response.Body)
	return err
}

func TestAClosedGatePassesOnlyTheModelsAndTheUsage(t *testing.T) {
	var got atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { got.Add(1) }))
	t.Cleanup(server.Close)
	client := compute.Guard(server.Client(), closedGate{})

	for _, one := range []struct {
		method, path string
		isPassed     bool
	}{
		{http.MethodGet, "/v1/models", true},
		{http.MethodGet, "/base/v1/usage", true},
		{http.MethodPost, "/v1/models", false},
		{http.MethodPost, "/v1/chat/completions", false},
		{http.MethodGet, "/v1/listen", false},
		{http.MethodPost, "/v1/anything-new", false},
	} {
		got.Store(0)
		err := send(t, client, one.method, server.URL+one.path, func() {})
		if isPassed := got.Load() == 1; isPassed != one.isPassed || errors.Is(err, permission.ErrNotAllowed) == one.isPassed {
			t.Errorf("%s %s reached the server: %v, with %v; want %v", one.method, one.path, isPassed, err, one.isPassed)
		}
	}
}

func TestAWithdrawnPermissionEndsTheAnswerThatIsRead(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := io.Copy(io.Discard, r.Body); err != nil {
			t.Error(err)
		}
		if err := http.NewResponseController(w).Flush(); err != nil {
			t.Error(err)
		}
		<-r.Context().Done()
	}))
	t.Cleanup(server.Close)
	gate := make(openGate)
	isAnswered := false

	err := send(t, compute.Guard(server.Client(), gate), http.MethodPost, server.URL+"/v1/chat/completions", func() {
		isAnswered = true
		close(gate)
	})

	if !isAnswered || !errors.Is(err, permission.ErrNotAllowed) {
		t.Errorf("reading the answer ended with %v, want %v", err, permission.ErrNotAllowed)
	}
}

func TestAWithdrawnPermissionEndsTheRequestThatWaits(t *testing.T) {
	gate := make(openGate)
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		if _, err := io.Copy(io.Discard, r.Body); err != nil {
			t.Error(err)
		}
		close(gate)
		<-r.Context().Done()
	}))
	t.Cleanup(server.Close)

	err := send(t, compute.Guard(server.Client(), gate), http.MethodPost, server.URL+"/v1/listen", func() {})

	if !errors.Is(err, permission.ErrNotAllowed) {
		t.Errorf("the request ended with %v, want %v", err, permission.ErrNotAllowed)
	}
}
