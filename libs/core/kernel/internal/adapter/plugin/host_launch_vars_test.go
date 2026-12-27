package plugin_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/pluginhost"
)

// A plugin process launched while the host endpoint serves receives its port.
func TestGetLaunchVars_ReportsHostPort(t *testing.T) {
	host := pluginhost.New(t, testsupport.GetMachine(), "desktop.notes")
	t.Cleanup(func() {
		if err := host.Management.Teardown.TeardownAll(context.WithoutCancel(t.Context()), time.Millisecond); err != nil {
			t.Error(err)
		}
	})
	lender, _ := lendEndpoint(host, hostendpoint.Address)
	lender.Update(func(l *hostendpoint.Lent) { l.ModelCalls = noModelCalls{} })

	vars, err := host.Supervision.Processes.GetLaunchVars(t.Context(), "md.numen.a", nil, host.Management.Mode.GetVaultPath(), 5, "t")
	if err != nil {
		t.Fatal(err)
	}
	served, err := host.Supervision.Services.OpenHostEndpoint(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if want := fmt.Sprintf("NUMEN_HOST_PORT=%d", served); served == 0 || !slices.Contains(vars, want) {
		t.Errorf("environment %v lacks %s", vars, want)
	}
}

// An endpoint that cannot start is reported and does not stop a plugin from launching.
func TestGetLaunchVars_HostEndpointStartFailureDoesNotStopLaunch(t *testing.T) {
	host := pluginhost.New(t, testsupport.GetMachine(), "desktop.notes")
	t.Cleanup(func() {
		if err := host.Management.Teardown.TeardownAll(context.WithoutCancel(t.Context()), time.Millisecond); err != nil {
			t.Error(err)
		}
	})
	lender, _ := lendEndpoint(host, "127.0.0.1:-1")
	lender.Update(func(l *hostendpoint.Lent) { l.ModelCalls = noModelCalls{} })
	var reported []error
	host.Supervision.Failures.SetErrorHandler(func(err error) { reported = append(reported, err) })

	vars, err := host.Supervision.Processes.GetLaunchVars(t.Context(), "md.numen.a", nil, host.Management.Mode.GetVaultPath(), 5, "t")
	if err != nil {
		t.Fatalf("the launch failed: %v", err)
	}
	for _, entry := range vars {
		if strings.HasPrefix(entry, "NUMEN_HOST_PORT=") {
			t.Errorf("environment %v names a host that is not serving", vars)
		}
	}
	if len(reported) != 1 || !strings.Contains(reported[0].Error(), "md.numen.a") {
		t.Errorf("reported %v", reported)
	}
}

// A plugin process learns the store the application was installed from, and nothing without one.
func TestGetLaunchVars_CarriesTheStore(t *testing.T) {
	host := pluginhost.New(t, testsupport.GetMachine(), "desktop.notes")
	t.Cleanup(func() {
		if err := host.Management.Teardown.TeardownAll(context.WithoutCancel(t.Context()), time.Millisecond); err != nil {
			t.Error(err)
		}
	})
	launch := func() []string {
		t.Helper()
		vars, err := host.Supervision.Processes.GetLaunchVars(t.Context(), "md.numen.a", nil, host.Management.Mode.GetVaultPath(), 5, "t")
		if err != nil {
			t.Fatal(err)
		}
		return vars
	}

	for _, entry := range launch() {
		if strings.HasPrefix(entry, "NUMEN_STORE=") {
			t.Errorf("environment %v names a store the application was not installed from", entry)
		}
	}
	host.Supervision.Services.SetStore("snap")
	if vars := launch(); !slices.Contains(vars, "NUMEN_STORE=snap") {
		t.Errorf("environment %v lacks the store", vars)
	}
}
