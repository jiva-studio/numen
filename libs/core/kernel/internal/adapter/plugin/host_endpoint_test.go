package plugin_test

import (
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/pluginhost"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
)

// The host endpoint serves only once something answers the calls on models, and
// stops when the host does.
func TestHost_OpenHostEndpointServesOnceModelCallsSet(t *testing.T) {
	host := pluginhost.New(t, testsupport.GetMachine(), "desktop.notes")
	lender, _ := lendEndpoint(host, hostendpoint.Address)
	if got, err := host.Supervision.Services.OpenHostEndpoint(t.Context()); err != nil || got != 0 {
		t.Fatalf("without model calls: port %d, %v", got, err)
	}

	lender.Update(func(l *hostendpoint.Lent) { l.ModelCalls = noModelCalls{} })
	first, err := host.Supervision.Services.OpenHostEndpoint(t.Context())
	if err != nil || first <= 0 {
		t.Fatalf("with model calls: port %d, %v", first, err)
	}
	again, err := host.Supervision.Services.OpenHostEndpoint(t.Context())
	if err != nil || again != first {
		t.Errorf("a second call opened port %d, %v, want %d", again, err, first)
	}

	if err := host.Management.Teardown.TeardownAll(t.Context(), time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if got, err := host.Supervision.Services.OpenHostEndpoint(t.Context()); got != 0 {
		t.Errorf("a closed host opened port %d, %v", got, err)
	}
}
