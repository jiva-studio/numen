package service_test

import (
	"errors"
	"net/http"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/tools-search-relevance/backend/api"
)

func TestAWriteAloneDoesNotStartCalibration(t *testing.T) {
	f := newFixture(t, 0.4)
	f.feed.Events = []string{host.EventFileAdded, host.EventFileChanged}
	f.deliverChanges(t)
	if len(f.search.EmbeddedBatches) != 0 {
		t.Fatal("a file that has yet to be indexed started calibration")
	}
	f.feed.Events = append(f.feed.Events, host.EventFileIndexed)
	f.deliverChanges(t)
	if got := len(f.search.EmbeddedBatches); got != 1 {
		t.Errorf("measurements = %d, want one after indexing", got)
	}
}

func TestOnlyAnIndexedChangeOrRemovalRetriesAnIncompleteMeasurement(t *testing.T) {
	f := newFixture(t, 0.4)
	f.search.ChunkCount = 49
	f.deliverChanges(t)
	f.search.ChunkCount = 60
	f.feed.Events = append(f.feed.Events, host.EventFileChanged)
	f.deliverChanges(t)
	if len(f.search.EmbeddedBatches) != 0 {
		t.Fatal("a notification without new indexed data retried the measurement")
	}
	f.feed.Events = append(f.feed.Events, host.EventFileRemoved)
	f.deliverChanges(t)
	if got := len(f.search.EmbeddedBatches); got != 1 {
		t.Errorf("measurements = %d, want one after removal", got)
	}
}

func TestTheLastIndexedFileStartsCalibrationWhenTheVectorsAreReady(t *testing.T) {
	f := newFixture(t, 0.4)
	f.search.State.IsReady = false
	f.deliverChanges(t)
	if len(f.search.EmbeddedBatches) != 0 {
		t.Fatal("the vault was measured before the vectors were ready")
	}
	f.search.State.IsReady = true
	f.feed.Events = append(f.feed.Events, host.EventFileIndexed)
	f.deliverChanges(t)
	if got := len(f.search.EmbeddedBatches); got != 1 {
		t.Errorf("measurements = %d, want one after the final file", got)
	}
}

func TestAManualFloorIsKeptWhileVectorsArePending(t *testing.T) {
	f := newFixture(t, 0.4)
	f.search.State.IsReady = false
	if status, failure := f.call(t, api.MethodSetFloor, api.SetFloorRequest{IsManual: true, Floor: 0.7}, &api.SetFloorResponse{}); status != http.StatusOK {
		t.Fatal(failure)
	}
	if err := f.search.SetSearchFloor(t.Context(), modelRecipe, 0); err != nil {
		t.Fatal(err)
	}
	f.deliverChanges(t)
	if stored, _ := f.search.GetStoredFloor(modelRecipe); stored != 0.7 || len(f.search.EmbeddedBatches) != 0 {
		t.Errorf("floor = %v, measurements = %d, want 0.7 and none", stored, len(f.search.EmbeddedBatches))
	}
}

func TestResetAndModelChangesReuseMeasurementsByRecipe(t *testing.T) {
	f := newFixture(t, 0.4)
	f.deliverChanges(t)
	f.feed.ID = "rebuilt"
	f.deliverChanges(t)
	f.search.SetModel("other", "other-recipe", 0.3)
	f.feed.Events = append(f.feed.Events, host.EventFileIndexed)
	f.deliverChanges(t)
	f.search.SetModel("test-model", modelRecipe, 0.4)
	f.feed.Events = append(f.feed.Events, host.EventFileIndexed)
	f.deliverChanges(t)
	if got := len(f.search.EmbeddedBatches); got != 2 {
		t.Errorf("measurements = %d, want one per recipe", got)
	}
}

func TestRetryAfterAFeedReadFailure(t *testing.T) {
	f := newFixture(t, 0.4)
	f.feed.ReadErr = host.ErrPermissionDenied
	if err := f.app.HandleEvent(t.Context(), filesChangedEvent); !errors.Is(err, f.feed.ReadErr) {
		t.Fatalf("HandleEvent = %v, want the read error", err)
	}
	f.feed.ReadErr = nil
	f.deliverChanges(t)
	if got := len(f.search.EmbeddedBatches); got != 1 {
		t.Errorf("measurements = %d, want one after retry", got)
	}
}

func (f *fixture) deliverChanges(t *testing.T) {
	t.Helper()
	if err := f.app.HandleEvent(t.Context(), filesChangedEvent); err != nil {
		t.Fatal(err)
	}
}
