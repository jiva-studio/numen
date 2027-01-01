package service_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock/clocktest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/changes"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/process/processtest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server/servertest"
	"github.com/jiva-studio/numen/plugins/tools-search-relevance/backend/api"
	"github.com/jiva-studio/numen/plugins/tools-search-relevance/backend/internal/adapter/floorrecords"
	"github.com/jiva-studio/numen/plugins/tools-search-relevance/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/tools-search-relevance/backend/service"
	"github.com/jiva-studio/numen/plugins/tools-search-relevance/backend/usecase/relevance"
)

const (
	token       = "plugin-token"
	modelRecipe = testsupport.ModelRecipe

	filesChangedEvent = "onFilesChanged:physics"
)

func getMeasuredAt() time.Time {
	return time.Date(2026, 10, 29, 12, 0, 0, 0, time.UTC)
}

// fixture is a plugin over a host that shows an embedded vault of 25 notes.
type fixture struct {
	feed      *testsupport.Feed
	app       *service.App
	search    *testsupport.Search
	queue     *testsupport.Tasks
	processes *processtest.Host
	web       *httptest.Server
}

func newFloorsHost(t *testing.T, search *testsupport.Search, feed *testsupport.Feed) relevance.Host {
	t.Helper()
	notes := testsupport.NewNotes(25)
	checkVault := func(id domain.VaultID) {
		if id != "" && id != "physics" {
			t.Errorf("the vault %q was opened, want the shown one", id)
		}
	}
	return relevance.Host{
		OpenFeed: func(id domain.VaultID) changes.Source {
			checkVault(id)
			return feed.Source()
		},
		Search: func(id domain.VaultID) relevance.Search {
			checkVault(id)
			return relevance.Search{Index: search, Policy: search}
		},
		GetVault: func(id domain.VaultID) host.NoteLookup {
			checkVault(id)
			return notes
		},
		Store: func(id domain.VaultID) relevance.Records {
			checkVault(id)
			return floorrecords.New(feed.Folder)
		},
	}
}

func newFixture(t *testing.T, hint float64) *fixture {
	t.Helper()
	search := testsupport.NewSearch(hint)
	feed := testsupport.NewFeed(testsupport.NewFolder())
	feed.Events = []string{host.EventFileIndexed}
	queue := &testsupport.Tasks{}
	processes := processtest.NewHost(t)
	app := service.NewAppOver(service.Hosts{
		Floors: newFloorsHost(t, search, feed),
		Queue:  queue,
	}, newFakeClock(getMeasuredAt()), processes.NewClient(t))

	handler, err := servertest.NewHandler(map[string]string{"NUMEN_PLUGIN_TOKEN": token}, app.Mount)
	if err != nil {
		t.Fatal(err)
	}
	web := httptest.NewServer(handler)
	t.Cleanup(web.Close)
	return &fixture{app: app, search: search, queue: queue, processes: processes, web: web, feed: feed}
}

func (f *fixture) call(t *testing.T, method string, req, res any) (int, server.APIError) {
	t.Helper()
	return f.callWith(t, token, method, req, res)
}

func (f *fixture) callWith(t *testing.T, bearer, method string, req, res any) (int, server.APIError) {
	t.Helper()
	body, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, f.web.URL+"/"+api.Service+"/"+method, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if bearer != "" {
		request.Header.Set("Authorization", "Bearer "+bearer)
	}
	response, err := f.web.Client().Do(request)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := response.Body.Close(); err != nil {
			t.Error(err)
		}
	})
	var failure server.APIError
	if response.StatusCode != http.StatusOK {
		if err := json.NewDecoder(response.Body).Decode(&failure); err != nil && response.StatusCode != http.StatusUnauthorized {
			t.Fatalf("status %d: %v", response.StatusCode, err)
		}
		return response.StatusCode, failure
	}
	if err := json.NewDecoder(response.Body).Decode(res); err != nil {
		t.Fatal(err)
	}
	return response.StatusCode, failure
}

func TestTheServiceCalibratesSetsAndReadsTheFloor(t *testing.T) {
	f := newFixture(t, 0.4)

	var got api.GetFloorResponse
	if status, failure := f.call(t, api.MethodGetFloor, api.GetFloorRequest{}, &got); status != http.StatusOK {
		t.Fatalf("get: %d %v", status, failure)
	}
	if got.Source != api.SourceModel || got.Floor != 0.4 || got.Model != "test-model" || got.Calibration != nil {
		t.Fatalf("before anything is kept: %+v", got)
	}

	var calibrated api.CalibrateFloorResponse
	if status, failure := f.call(t, api.MethodCalibrateFloor, api.CalibrateFloorRequest{}, &calibrated); status != http.StatusOK {
		t.Fatalf("calibrate: %d %v", status, failure)
	}
	state := calibrated.State
	if calibrated.Outcome != api.OutcomeCalibrated || state.Source != api.SourceCalibrated || state.Floor < 0.51 || state.Floor > 0.53 {
		t.Errorf("calibrated %+v", calibrated)
	}
	c := state.Calibration
	if c == nil || c.QueryCount != 25 || c.ChunkCount != 60 || len(c.Histogram) != 20 || c.Histogram[10] != 25*60 ||
		c.CalibratedAt != getMeasuredAt().Unix() {
		t.Errorf("calibration %+v", c)
	}

	var set api.SetFloorResponse
	if status, failure := f.call(t, api.MethodSetFloor, api.SetFloorRequest{IsManual: true, Floor: 0.7}, &set); status != http.StatusOK {
		t.Fatalf("set: %d %v", status, failure)
	}
	if set.State.Source != api.SourceManual || set.State.Floor != 0.7 || !set.State.IsManual || set.State.ManualFloor != 0.7 {
		t.Errorf("set %+v", set)
	}
	if stored, _ := f.search.GetStoredFloor(modelRecipe); stored != 0.7 {
		t.Errorf("the host applies %v, want 0.7", stored)
	}

	f.search.Best = 1
	var probe api.ProbeFloorResponse
	if status, failure := f.call(t, api.MethodProbeFloor, api.ProbeFloorRequest{Query: "entropy"}, &probe); status != http.StatusOK {
		t.Fatalf("probe: %d %v", status, failure)
	}
	if probe.BestSimilarity < 0.99 || probe.Floor != 0.7 || !probe.DoesPass {
		t.Errorf("probe %+v", probe)
	}
}

func TestTheServiceAnswersCodesForWhatItCannotServe(t *testing.T) {
	f := newFixture(t, 0.4)

	_, failure := f.call(t, api.MethodSetFloor, api.SetFloorRequest{IsManual: true, Floor: 2}, &api.SetFloorResponse{})
	if failure.Code != server.CodeInvalidArgument || failure.Message != "error.invalidThreshold" {
		t.Errorf("a floor above one gave %+v", failure)
	}
	f.search.EmbedErr = host.ErrEmbeddingFailed
	_, failure = f.call(t, api.MethodCalibrateFloor, api.CalibrateFloorRequest{}, &api.CalibrateFloorResponse{})
	if failure.Code != server.CodeUnavailable || failure.Message != "error.modelFailed" {
		t.Errorf("a model that fails gave %+v", failure)
	}
	_, failure = f.call(t, api.MethodProbeFloor, api.ProbeFloorRequest{Query: "entropy"}, &api.ProbeFloorResponse{})
	if failure.Code != server.CodeUnavailable {
		t.Errorf("a probe on a model that fails gave %+v", failure)
	}
	f.search.StateErr = host.ErrPermissionDenied
	_, failure = f.call(t, api.MethodGetFloor, api.GetFloorRequest{}, &api.GetFloorResponse{})
	if failure.Code != server.CodePermissionDenied || failure.Message != "error.internal" {
		t.Errorf("a permission the manifest lacks gave %+v", failure)
	}
}

func TestACallWithoutTheTokenOfTheHostIsRefused(t *testing.T) {
	f := newFixture(t, 0.4)
	status, _ := f.callWith(t, "", api.MethodGetFloor, api.GetFloorRequest{}, &api.GetFloorResponse{})
	if status != http.StatusUnauthorized {
		t.Errorf("a call without the token gave status %d", status)
	}
	status, _ = f.callWith(t, "another-token", api.MethodGetFloor, api.GetFloorRequest{}, &api.GetFloorResponse{})
	if status != http.StatusUnauthorized {
		t.Errorf("a call with another token gave status %d", status)
	}
}

func TestAnIndexedFileMeasuresTheVaultOnceHoweverOftenItRepeats(t *testing.T) {
	ctx := t.Context()
	f := newFixture(t, 0.4)
	for range 3 {
		if err := f.app.HandleEvent(ctx, filesChangedEvent); err != nil {
			t.Fatal(err)
		}
	}
	if batches := f.search.EmbeddedBatches; len(batches) != 1 {
		t.Errorf("the vault was measured %d times, want once", len(batches))
	}
	if stored, found := f.search.GetStoredFloor(modelRecipe); !found || stored < 0.51 || stored > 0.53 {
		t.Errorf("the host applies %v (%v), want the measured floor", stored, found)
	}
	if f.search.FloorWriteCount != 1 {
		t.Errorf("the floor was written %d times, want once", f.search.FloorWriteCount)
	}
}

func TestOtherEventsMeasureNothing(t *testing.T) {
	f := newFixture(t, 0.4)

	for _, event := range []string{"onVaultOpened:physics", "onIndexChanged:physics"} {
		if err := f.app.HandleEvent(t.Context(), event); err != nil {
			t.Fatal(err)
		}
	}

	if _, found := f.search.GetStoredFloor(modelRecipe); found || len(f.search.EmbeddedBatches) != 0 {
		t.Error("an event outside the file change feed measured the vault")
	}
}

func TestAnEventForAnotherVaultMeasuresThatVault(t *testing.T) {
	search := testsupport.NewSearch(0.4)
	feed := testsupport.NewFeed(testsupport.NewFolder())
	feed.Events = []string{host.EventFileIndexed}
	opened := map[domain.VaultID]bool{}
	app := service.NewAppOver(service.Hosts{
		Floors: relevance.Host{
			OpenFeed: func(id domain.VaultID) changes.Source {
				opened[id] = true
				return feed.Source()
			},
			Search: func(id domain.VaultID) relevance.Search {
				opened[id] = true
				return relevance.Search{Index: search, Policy: search}
			},
			GetVault: func(id domain.VaultID) host.NoteLookup {
				opened[id] = true
				return testsupport.NewNotes(25)
			},
			Store: func(id domain.VaultID) relevance.Records {
				opened[id] = true
				return floorrecords.New(testsupport.NewFolder())
			},
		},
		Queue: &testsupport.Tasks{},
	}, newFakeClock(getMeasuredAt()), nil)
	if _, err := servertest.NewHandler(map[string]string{"NUMEN_PLUGIN_TOKEN": token}, app.Mount); err != nil {
		t.Fatal(err)
	}

	if err := app.HandleEvent(t.Context(), "onFilesChanged:chemistry"); err != nil {
		t.Fatal(err)
	}

	if len(opened) != 1 || !opened["chemistry"] {
		t.Errorf("opened %v, want only the vault of the event", opened)
	}
	if _, found := search.GetStoredFloor(modelRecipe); !found {
		t.Error("the vault of the event was not measured")
	}
}

func TestAFailedMeasurementIsListedAsATaskAndAFinishedOneRemovesIt(t *testing.T) {
	ctx := t.Context()
	f := newFixture(t, 0.4)

	f.search.EmbedErr = host.ErrEmbeddingFailed
	if err := f.app.HandleEvent(ctx, filesChangedEvent); !errors.Is(err, host.ErrEmbeddingFailed) {
		t.Fatalf("got %v, want the failure of the model", err)
	}
	tasks := f.queue.Shown
	if len(tasks) != 1 || tasks[0].FailureReason != "error.modelFailed" || tasks[0].CompletedCount != 0 || tasks[0].TotalCount != 0 {
		t.Fatalf("tasks %+v, want the failure listed with zero counts", tasks)
	}

	f.search.EmbedErr = nil
	if err := f.app.HandleEvent(ctx, filesChangedEvent); err != nil {
		t.Fatal(err)
	}
	if tasks := f.queue.Shown; len(tasks) != 0 {
		t.Errorf("tasks %v, want the failure taken out", tasks)
	}

	canceledCtx, cancel := context.WithCancel(ctx)
	cancel()
	if err := f.app.HandleEvent(canceledCtx, filesChangedEvent); !errors.Is(err, context.Canceled) || strings.Contains(err.Error(), "report the task") {
		t.Errorf("canceled event gave %v, want context.Canceled and no report of a task", err)
	}
	if tasks := f.queue.Shown; len(tasks) != 0 {
		t.Errorf("canceled event listed tasks %v, want none", tasks)
	}
}

type failingQueue struct {
	host.Queue
	reportErr error
	finishErr error
}

func (q failingQueue) ReportTask(ctx context.Context, task host.Task) error {
	if q.reportErr != nil {
		return q.reportErr
	}
	return q.Queue.ReportTask(ctx, task)
}

func (q failingQueue) FinishTask(ctx context.Context, id string) error {
	if q.finishErr != nil {
		return q.finishErr
	}
	return q.Queue.FinishTask(ctx, id)
}

func TestMountAndEventReportingValidateDependenciesAndQueueErrors(t *testing.T) {
	if _, err := servertest.NewHandler(map[string]string{"NUMEN_PLUGIN_TOKEN": token}, service.NewApp().Mount); !errors.Is(err, hostcall.ErrNoHost) {
		t.Errorf("Mount without host env gave %v, want ErrNoHost", err)
	}

	search := testsupport.NewSearch(0.4)
	feed := testsupport.NewFeed(testsupport.NewFolder())
	feed.Events = []string{host.EventFileIndexed}
	floors := newFloorsHost(t, search, feed)
	queue := &testsupport.Tasks{}
	clk := newFakeClock(getMeasuredAt())

	for _, tc := range []struct {
		name  string
		hosts service.Hosts
	}{
		{"missing search", service.Hosts{Floors: relevance.Host{GetVault: floors.GetVault, Store: floors.Store}, Queue: queue}},
		{"missing vault", service.Hosts{Floors: relevance.Host{Search: floors.Search, Store: floors.Store}, Queue: queue}},
		{"missing store", service.Hosts{Floors: relevance.Host{Search: floors.Search, GetVault: floors.GetVault}, Queue: queue}},
		{"missing queue", service.Hosts{Floors: floors}},
		{"missing feed", service.Hosts{Floors: relevance.Host{Search: floors.Search, GetVault: floors.GetVault, Store: floors.Store}, Queue: queue}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := service.NewAppOver(tc.hosts, clk, nil)
			if _, err := servertest.NewHandler(map[string]string{"NUMEN_PLUGIN_TOKEN": token}, app.Mount); err == nil {
				t.Error("Mount succeeded with incomplete host")
			}
		})
	}

	errReport := errors.New("report task failed")
	errFinish := errors.New("finish task failed")

	appReportFail := service.NewAppOver(service.Hosts{
		Floors: floors,
		Queue:  failingQueue{Queue: queue, reportErr: errReport},
	}, clk, nil)
	if _, err := servertest.NewHandler(map[string]string{"NUMEN_PLUGIN_TOKEN": token}, appReportFail.Mount); err != nil {
		t.Fatal(err)
	}
	search.EmbedErr = host.ErrEmbeddingFailed
	err := appReportFail.HandleEvent(t.Context(), filesChangedEvent)
	if !errors.Is(err, host.ErrEmbeddingFailed) || !errors.Is(err, errReport) {
		t.Errorf("HandleEvent with failing ReportTask gave %v, want both errors", err)
	}

	search.EmbedErr = nil
	appFinishFail := service.NewAppOver(service.Hosts{
		Floors: floors,
		Queue:  failingQueue{Queue: queue, finishErr: errFinish},
	}, clk, nil)
	if _, err := servertest.NewHandler(map[string]string{"NUMEN_PLUGIN_TOKEN": token}, appFinishFail.Mount); err != nil {
		t.Fatal(err)
	}
	if err := appFinishFail.HandleEvent(t.Context(), filesChangedEvent); !errors.Is(err, errFinish) {
		t.Errorf("HandleEvent with failing FinishTask gave %v, want errFinish", err)
	}
}

func TestAnEventBeforeTheAppIsMountedIsIgnored(t *testing.T) {
	app := service.NewApp()
	if err := app.HandleEvent(t.Context(), filesChangedEvent); err != nil {
		t.Errorf("got %v, want the event ignored", err)
	}
}

func newFakeClock(start time.Time) *clocktest.Fake {
	source := new(clocktest.Fake)
	source.Set(start)
	return source
}

func TestAnEventReleasesTheProcessOnceItIsHandled(t *testing.T) {
	f := newFixture(t, 0.4)

	if err := f.app.HandleEvent(t.Context(), filesChangedEvent); err != nil {
		t.Fatal(err)
	}

	if releases := f.processes.CountReleases(); releases != 1 {
		t.Errorf("releases = %d, want 1", releases)
	}
}

func TestAnEventThatFailsReleasesTheProcessToo(t *testing.T) {
	f := newFixture(t, 0.4)
	f.search.EmbedErr = host.ErrEmbeddingFailed

	if err := f.app.HandleEvent(t.Context(), filesChangedEvent); err == nil {
		t.Fatal("the measurement succeeded without embeddings")
	}

	if releases := f.processes.CountReleases(); releases != 1 {
		t.Errorf("releases = %d, want 1", releases)
	}
}

func TestACallOfTheSettingsViewKeepsTheProcess(t *testing.T) {
	f := newFixture(t, 0.4)
	var state api.GetFloorResponse

	if status, failure := f.call(t, api.MethodGetFloor, api.GetFloorRequest{}, &state); status != http.StatusOK {
		t.Fatalf("GetFloor = %d %+v", status, failure)
	}

	if releases := f.processes.CountReleases(); releases != 0 {
		t.Errorf("releases = %d, want none", releases)
	}
}

func TestNewAppReadsReleaserFromEnvironment(t *testing.T) {
	processes := processtest.NewHost(t)
	for key, value := range processes.GetLaunchVars() {
		t.Setenv(key, value)
	}
	app := service.NewApp()
	if err := app.HandleEvent(t.Context(), "onVaultOpened:physics"); err != nil {
		t.Fatal(err)
	}
	if releases := processes.CountReleases(); releases != 1 {
		t.Errorf("releases = %d, want 1", releases)
	}
}
