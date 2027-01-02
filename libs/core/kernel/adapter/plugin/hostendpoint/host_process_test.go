package hostendpoint

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/transport"
)

type releasedProcesses struct {
	mu        sync.Mutex
	pluginIDs []string
	stopping  string
}

func (r *releasedProcesses) ReleaseProcess(_ context.Context, pluginID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.pluginIDs = append(r.pluginIDs, pluginID)
}

func (r *releasedProcesses) IsStoppingProcess(token string) bool {
	return r.stopping != "" && token == r.stopping
}

func (r *releasedProcesses) list() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.pluginIDs)
}

func newProcessClient(t *testing.T, released *releasedProcesses, token string) numenv1connect.HostProcessServiceClient {
	t.Helper()
	callers := newCallers().asCallers()
	callers.Processes = ProcessUseCases{Release: released}
	mux := http.NewServeMux()
	endpoint := &Endpoint{callers: callers}
	mux.Handle(numenv1connect.NewHostProcessServiceHandler(&processEndpoint{endpoint: endpoint}, endpoint.newPermissionOption()))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return numenv1connect.NewHostProcessServiceClient(server.Client(), server.URL, connect.WithInterceptors(transport.CreateAuthInterceptor(token)))
}

// A plugin releases its own process: the token names the plugin.
func TestAPluginReleasesItsOwnProcess(t *testing.T) {
	released := &releasedProcesses{}
	client := newProcessClient(t, released, "token-a")

	if _, err := client.ReleaseProcess(t.Context(), connect.NewRequest(&v1.ReleaseProcessRequest{})); err != nil {
		t.Fatal(err)
	}

	if got := released.list(); !slices.Equal(got, []string{"md.numen.a"}) {
		t.Errorf("released %v, want md.numen.a", got)
	}
}

func TestAnUnknownTokenReleasesNothing(t *testing.T) {
	released := &releasedProcesses{}
	client := newProcessClient(t, released, "token-of-nobody")

	_, err := client.ReleaseProcess(t.Context(), connect.NewRequest(&v1.ReleaseProcessRequest{}))

	if connect.CodeOf(err) != connect.CodeUnauthenticated || len(released.list()) != 0 {
		t.Errorf("release = %v with %v released, want it unauthenticated", err, released.list())
	}
}

func TestTheTokenOfAProcessTheHostStopsHasItsReleaseAnswered(t *testing.T) {
	released := &releasedProcesses{stopping: "token-of-a-stopping-process"}
	client := newProcessClient(t, released, "token-of-a-stopping-process")

	_, err := client.ReleaseProcess(t.Context(), connect.NewRequest(&v1.ReleaseProcessRequest{}))

	if err != nil || len(released.list()) != 0 {
		t.Errorf("release = %v with %v released, want it answered with nothing released", err, released.list())
	}
}

func TestTheTokenOfAProcessTheHostStopsMakesNoOtherCall(t *testing.T) {
	client := newProcessClient(t, &releasedProcesses{stopping: "token-of-a-stopping-process"}, "token-of-a-stopping-process")

	_, err := client.KeepProcess(t.Context(), connect.NewRequest(&v1.KeepProcessRequest{Keep: true}))

	if connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Errorf("keep = %v, want it unauthenticated", err)
	}
}

func TestProcessServiceWithoutOperations(t *testing.T) {
	endpoint := &processEndpoint{endpoint: &Endpoint{callers: newCallers().asCallers()}}
	ctx := t.Context()
	_, release := endpoint.ReleaseProcess(ctx, authorizeAsA(connect.NewRequest(&v1.ReleaseProcessRequest{})))
	_, keep := endpoint.KeepProcess(ctx, authorizeAsA(connect.NewRequest(&v1.KeepProcessRequest{})))
	_, details := endpoint.ReportDetails(ctx, authorizeAsA(connect.NewRequest(&v1.ReportDetailsRequest{Revision: 1})))
	checkHostCodes(t, connect.CodeUnavailable, map[string]error{"release": release, "keep": keep, "details": details})
	_, keep = endpoint.KeepProcess(ctx, connect.NewRequest(&v1.KeepProcessRequest{}))
	_, details = endpoint.ReportDetails(ctx, connect.NewRequest(&v1.ReportDetailsRequest{Revision: 1}))
	checkHostCodes(t, connect.CodeUnauthenticated, map[string]error{"keep": keep, "details": details})
	endpoint.endpoint.callers.Processes = ProcessUseCases{}
	_, keep = endpoint.KeepProcess(ctx, authorizeAsA(connect.NewRequest(&v1.KeepProcessRequest{})))
	_, details = endpoint.ReportDetails(ctx, authorizeAsA(connect.NewRequest(&v1.ReportDetailsRequest{Revision: 1})))
	if connect.CodeOf(keep) != connect.CodeUnavailable || connect.CodeOf(details) != connect.CodeUnauthenticated {
		t.Errorf("keep = %v, details = %v, want unavailable and unauthenticated", keep, details)
	}
}

func TestProcessReleaseRequiresBearerForStoppingProcess(t *testing.T) {
	endpoint := &Endpoint{callers: newCallers().asCallers()}
	endpoint.callers.Processes = ProcessUseCases{Release: &releasedProcesses{stopping: "token-old"}}
	if endpoint.isStoppingCaller("token-old") || endpoint.isStoppingCaller("Bearer token-a") || !endpoint.isStoppingCaller("Bearer token-old") {
		t.Error("expected only the bearer token of the stopping process to qualify")
	}
	endpoint.callers.Processes = ProcessUseCases{}
	if endpoint.isStoppingCaller("Bearer token-old") {
		t.Error("process without release support qualified")
	}
	endpoint.callers.Processes = nil
	if endpoint.isStoppingCaller("Bearer token-old") {
		t.Error("host without processes accepted a stopping token")
	}
}

type detailReportFunc func(id, token string, revision uint64, rows []plugin.ProcessDetail) bool

func (f detailReportFunc) SetDetails(id, token string, revision uint64, rows []plugin.ProcessDetail) bool {
	return f(id, token, revision, rows)
}

func TestProcessDetailsEnforceTheByteAndRowLimitsBeforePublishing(t *testing.T) {
	callers := newCallers().asCallers()
	var published int
	callers.Processes = ProcessUseCases{Details: detailReportFunc(func(_ string, _ string, _ uint64, rows []plugin.ProcessDetail) bool {
		published = len(rows)
		return true
	})}
	endpoint := processEndpoint{endpoint: &Endpoint{callers: callers}}
	report := func(revision uint64, rows []*v1.ProcessDetail) error {
		req := connect.NewRequest(&v1.ReportDetailsRequest{Details: rows, Revision: revision})
		req.Header().Set("Authorization", "Bearer token-a")
		reply, err := endpoint.ReportDetails(t.Context(), req)
		if err == nil && reply == nil {
			t.Fatal("missing response for report")
		}
		return err
	}
	rows := make([]*v1.ProcessDetail, 0, 16)
	for i := range 16 {
		rows = append(rows, &v1.ProcessDetail{Label: strconv.Itoa(i), Value: strings.Repeat("é", 48)})
	}
	rows[0].Label = strings.Repeat("é", 48)
	if err := report(1, rows); err != nil || published != len(rows) {
		t.Fatalf("valid report: error = %v, published = %d", err, published)
	}
	if err := report(0, rows[:1]); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Errorf("missing revision: %v", err)
	}
	tooLong := strings.Repeat("é", 48) + "x"
	for _, invalid := range [][]*v1.ProcessDetail{
		append(rows, &v1.ProcessDetail{Label: "extra", Value: "x"}),
		{{Label: "", Value: "x"}}, {{Label: "x", Value: ""}},
		{{Label: tooLong, Value: "x"}}, {{Label: "x", Value: tooLong}},
	} {
		if err := report(2, invalid); connect.CodeOf(err) != connect.CodeInvalidArgument || published != len(rows) {
			t.Errorf("invalid report: error = %v, published = %d", err, published)
		}
	}
}

func TestInvalidDetailReportsPreserveTheRunningDetails(t *testing.T) {
	callers := newCallers().asCallers()
	var details []plugin.ProcessDetail
	callers.Processes = ProcessUseCases{Details: detailReportFunc(func(id, token string, _ uint64, rows []plugin.ProcessDetail) bool {
		if id != "md.numen.a" || token != "token-a" {
			return false
		}
		details = slices.Clone(rows)
		return true
	})}
	endpoint := processEndpoint{endpoint: &Endpoint{callers: callers}}
	report := func(rows ...*v1.ProcessDetail) error {
		req := connect.NewRequest(&v1.ReportDetailsRequest{Details: rows, Revision: 1})
		req.Header().Set("Authorization", "Bearer token-a")
		_, err := endpoint.ReportDetails(t.Context(), req)
		return err
	}
	row := &v1.ProcessDetail{Label: "Layout", Value: "CPU"}
	if err := report(row); err != nil {
		t.Fatal(err)
	}
	if err := report(row, row); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("duplicate detail: %v", err)
	}
	if want := []plugin.ProcessDetail{{Label: "Layout", Value: "CPU"}}; !slices.Equal(details, want) {
		t.Fatalf("details = %v", details)
	}
	if err := report(); err != nil || len(details) != 0 {
		t.Fatalf("close: %v, details %v", err, details)
	}
}

type keptProcesses struct {
	mu         sync.Mutex
	asks       []string
	persistent string
}

func (k *keptProcesses) KeepProcess(pluginID string, keep bool) error {
	if pluginID != k.persistent {
		return plugin.ErrNotPersistent
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	answer := "release"
	if keep {
		answer = "keep"
	}
	k.asks = append(k.asks, pluginID+" "+answer)
	return nil
}

func newKeepClient(t *testing.T, kept *keptProcesses, token string) numenv1connect.HostProcessServiceClient {
	t.Helper()
	callers := newCallers().asCallers()
	callers.Processes = ProcessUseCases{Keep: kept}
	mux := http.NewServeMux()
	mux.Handle(numenv1connect.NewHostProcessServiceHandler(&processEndpoint{endpoint: &Endpoint{callers: callers}}))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return numenv1connect.NewHostProcessServiceClient(server.Client(), server.URL, connect.WithInterceptors(transport.CreateAuthInterceptor(token)))
}

// A plugin asks to keep its own backend and later stops asking: the token names the plugin.
func TestAPluginAsksToKeepItsOwnBackend(t *testing.T) {
	kept := &keptProcesses{persistent: "md.numen.a"}
	client := newKeepClient(t, kept, "token-a")

	for _, keep := range []bool{true, false} {
		if _, err := client.KeepProcess(t.Context(), connect.NewRequest(&v1.KeepProcessRequest{Keep: keep})); err != nil {
			t.Fatal(err)
		}
	}

	if !slices.Equal(kept.asks, []string{"md.numen.a keep", "md.numen.a release"}) {
		t.Errorf("asks = %v, want keep then release of md.numen.a", kept.asks)
	}
}

func TestAPluginWhoseBackendIsNotPersistentIsRefusedTheKeep(t *testing.T) {
	kept := &keptProcesses{persistent: "md.numen.other"}
	client := newKeepClient(t, kept, "token-a")

	_, err := client.KeepProcess(t.Context(), connect.NewRequest(&v1.KeepProcessRequest{Keep: true}))

	if connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Errorf("keep = %v, want FAILED_PRECONDITION", err)
	}
}
