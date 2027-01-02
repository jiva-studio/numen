package supervision

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/lifecycle"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/process"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/security"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/transport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

type countingCloser struct {
	closes int
	err    error
}

func (c *countingCloser) Close() error {
	c.closes++
	return c.err
}

func TestClosingPipesCollectsFailuresAndIgnoresAlreadyClosedPipes(t *testing.T) {
	first, second := errors.New("first failed"), errors.New("second failed")
	processes := &Processes{}
	processes.HoldStdin("p", 1, &countingCloser{err: first})
	processes.HoldStdin("p", 2, &countingCloser{err: second})
	processes.HoldStdin("q", 1, &countingCloser{err: os.ErrClosed})
	if got := processes.CountStdins(); got != 3 {
		t.Errorf("pipes = %d, want three", got)
	}
	err := processes.CloseAllStdins()
	if !errors.Is(err, first) || !errors.Is(err, second) || errors.Is(err, os.ErrClosed) || processes.CountStdins() != 0 {
		t.Errorf("error = %v, pipes = %d", err, processes.CountStdins())
	}
	if err := processes.CloseAllStdins(); err != nil {
		t.Errorf("second close: %v", err)
	}
}

func TestClosingOnePipeReportsFailureOnlyOnce(t *testing.T) {
	failure := errors.New("pipe failed")
	var reports []error
	processes := &Processes{report: func(err error) { reports = append(reports, err) }}
	processes.HoldStdin("p", 1, &countingCloser{err: failure})
	processes.HoldStdin("p", 2, &countingCloser{err: os.ErrClosed})
	processes.CloseStdin("p", 1)
	processes.CloseStdin("p", 1)
	processes.CloseStdin("p", 2)
	if len(reports) != 1 || !errors.Is(reports[0], failure) || processes.CountStdins() != 0 {
		t.Errorf("reports = %v, pipes = %d", reports, processes.CountStdins())
	}
}

func TestFailedLaunchInvalidatesTheTokenWithoutRecordingAStart(t *testing.T) {
	var dropped []string
	sups := NewSupervisors(func(error) {}, func(id string) { dropped = append(dropped, id) })
	plug := manifest.DiscoveredPlugin{Manifest: manifest.Manifest{ID: mapsID}}
	sup := sups.Register(plug)
	start := sup.SetActivating(plugin.Holder{})
	processes := NewProcesses(sups, testsupport.NewClock(), func(error) {}, nil, nil, nil)
	recorder := &outputRecorder{}
	processes.Output.Set(recorder.Record)
	failure := errors.New("launch failed")
	var token string
	processes.SetLauncher(func(_ context.Context, _ manifest.DiscoveredPlugin, _ int, value string) (*os.Process, io.ReadCloser, error) {
		token = value
		assertCaller(t, sups, token, mapsID)
		return nil, nil, failure
	})
	endpoint, err := processes.Start(t.Context(), Launch{Plugin: plug, Start: start}, sup)
	if !errors.Is(err, failure) || token == "" || !IsNoEndpoint(endpoint) || len(recorder.List()) != 0 || len(dropped) != 1 {
		t.Errorf("endpoint = %+v, error = %v, logs = %v, dropped = %v", endpoint, err, recorder.List(), dropped)
	}
	assertCaller(t, sups, token, "")
}

func TestListenerValidationReportsTheMissingListener(t *testing.T) {
	m := manifest.Manifest{}
	m.Contributes.Listeners = manifest.Listeners{{Name: "first"}, {Name: "second"}}
	err := checkReportedListeners(m, map[string]int{"first": 4100})
	if !errors.Is(err, ErrListenerNotReported) || !strings.Contains(err.Error(), "second") {
		t.Errorf("error = %v", err)
	}
	if err := checkReportedListeners(m, map[string]int{"first": 4100, "second": 4200}); err != nil {
		t.Error(err)
	}
}

func TestActivationPolicyPreservesAnExplicitDeadline(t *testing.T) {
	processes := &Processes{}
	processes.SetActivationPolicy(lifecycle.ActivationPolicy{Timeout: 3 * time.Second})
	if got := processes.GetActivationTimeout(); got != 3*time.Second {
		t.Errorf("timeout = %v", got)
	}
}

func TestCloseStdinClosesOnlyThePipeOfTheGivenProcess(t *testing.T) {
	processes := &Processes{}
	older, newer := &countingCloser{}, &countingCloser{}
	processes.HoldStdin("p", 1, older)
	processes.HoldStdin("p", 2, newer)

	processes.CloseStdin("p", 1)

	if older.closes != 1 || newer.closes != 0 {
		t.Errorf("the pipes were closed %d and %d times, want the one of process 1 once", older.closes, newer.closes)
	}
}

func TestCloseAllStdinsReturnsNoErrorForPipesThatClose(t *testing.T) {
	processes := &Processes{}
	first, second := &countingCloser{}, &countingCloser{}
	processes.HoldStdin("p", 1, first)
	processes.HoldStdin("q", 2, second)

	if err := processes.CloseAllStdins(); err != nil {
		t.Errorf("CloseAllStdins() = %v, want no error", err)
	}
	if first.closes != 1 || second.closes != 1 {
		t.Errorf("the pipes were closed %d and %d times, want each once", first.closes, second.closes)
	}
}

func TestGetProcessLimitsReturnsTheLimitsThatAreSet(t *testing.T) {
	processes := &Processes{}
	want := process.Limits{CPULimitSeconds: 60}

	processes.SetProcessLimits(want)

	if got := processes.GetProcessLimits(); got != want {
		t.Errorf("the limits of a launch are %+v, want %+v", got, want)
	}
}

func TestDropRemovesTheEndpointOfAPlugin(t *testing.T) {
	supervisors := NewSupervisors(func(error) {}, func(string) {})
	supervisors.SetEndpoint("p", transport.Endpoint{Host: "127.0.0.1", Port: 4321, Token: "old"})
	supervisors.Clients().Add("old", transport.NewNetworkTransport())

	supervisors.Drop("p")
	if supervisors.Clients().Has("old") {
		t.Error("the old endpoint client remains registered")
	}

	if endpoint, isKnown := supervisors.GetEndpoint("p"); isKnown {
		t.Errorf("the endpoint %+v is known after the drop", endpoint)
	}
}

func TestExecutableResolutionRejectsMissingAndInvalidPaths(t *testing.T) {
	plug := manifest.DiscoveredPlugin{Dir: t.TempDir(), Manifest: manifest.Manifest{ID: mapsID}}
	if _, err := resolvePluginBinary(plug); !errors.Is(err, security.ErrEmptyEntrypoint) {
		t.Errorf("empty entrypoint = %v", err)
	}
	plug.Manifest.Backend.Entrypoint = "missing"
	if _, err := resolvePluginBinary(plug); err == nil {
		t.Error("a missing executable was accepted")
	}
}

func TestAnAbsentEndpointHasNoShutdownCall(t *testing.T) {
	if got := CreateNoEndpoint(); got != (transport.Endpoint{}) || !IsNoEndpoint(got) {
		t.Errorf("empty endpoint = %+v", got)
	}
	if createRPCShutdown(CreateNoEndpoint(), nil, 0) != nil {
		t.Error("a missing endpoint has a shutdown call")
	}
	for _, endpoint := range []transport.Endpoint{{Host: "inprocess"}, {Port: 4000}} {
		if IsNoEndpoint(endpoint) {
			t.Errorf("endpoint %+v was reported as absent", endpoint)
		}
	}
}
