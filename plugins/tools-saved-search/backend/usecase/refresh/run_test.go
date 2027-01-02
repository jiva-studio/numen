package refresh

import (
	"context"
	"errors"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/domain/resultcache"
	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/internal/adapter/recordjson"
)

func TestRunSearchWaitPageSizePollingPaginationAndErrors(t *testing.T) {
	t.Run("polling and pagination merge staleness and check read parameters", func(t *testing.T) {
		rig := newFakeRig(t, 0)
		rig.setSearchNote(unitPathA, unitIDA, unitQueryA)
		rig.search.onGet = func(_ context.Context, _ string, read host.SearchRead, call int) (host.SearchState, error) {
			switch call {
			case 1:
				return host.SearchState{IsRunning: true}, nil
			case 2:
				return host.SearchState{
					Results:       []host.SearchResult{{Path: "A.md", Text: "one", Kind: "note"}},
					NextPageToken: "p2",
					IsStale:       false,
				}, nil
			default:
				if read.PageToken != "p2" {
					t.Errorf("page 2 token = %q, want p2", read.PageToken)
				}
				return host.SearchState{
					Results: []host.SearchResult{{Path: "B.md", Text: "two", Kind: "note"}},
					IsStale: true,
				}, nil
			}
		}

		rec, err := rig.interactive.RunNow(t.Context(), unitVault, unitPathA)
		if err != nil {
			t.Fatal(err)
		}
		if len(rig.search.reads) != 3 {
			t.Fatalf("getCalls = %d, want 3", len(rig.search.reads))
		}
		if rig.search.reads[0].Wait != 30*time.Second || rig.search.reads[0].PageSize != 100 {
			t.Errorf("first read = %+v, want Wait=30s PageSize=100", rig.search.reads[0])
		}
		if rig.search.reads[2].Wait != 0 || rig.search.reads[2].PageSize != 100 {
			t.Errorf("page 2 read = %+v, want Wait=0 PageSize=100", rig.search.reads[2])
		}
		if len(rec.Results) != 2 || rec.StaleSince == nil {
			t.Errorf("record = %+v, want 2 results and StaleSince set from page 2", rec)
		}
		if len(rig.log.getMessages()) != 0 {
			t.Errorf("unexpected debug logs: %v", rig.log.getMessages())
		}
	})

	t.Run("every page is read in order", func(t *testing.T) {
		rig := newFakeRig(t, 0)
		rig.setSearchNote(unitPathA, unitIDA, unitQueryA)
		pages := map[string]host.SearchState{
			"":   {Results: []host.SearchResult{{Path: "A.md"}}, NextPageToken: "p2"},
			"p2": {Results: []host.SearchResult{{Path: "B.md"}}, NextPageToken: "p3"},
			"p3": {Results: []host.SearchResult{{Path: "C.md"}}},
		}
		rig.search.onGet = func(_ context.Context, _ string, read host.SearchRead, _ int) (host.SearchState, error) {
			page, ok := pages[read.PageToken]
			if !ok {
				t.Fatalf("unexpected or repeated page token %q", read.PageToken)
			}
			delete(pages, read.PageToken)
			return page, nil
		}

		rec, err := rig.interactive.RunNow(t.Context(), unitVault, unitPathA)
		if err != nil {
			t.Fatal(err)
		}
		var paths []string
		for _, result := range rec.Results {
			paths = append(paths, result.Path)
		}
		if !slices.Equal(paths, []string{"A.md", "B.md", "C.md"}) {
			t.Errorf("results = %v, want those of the three pages", paths)
		}
	})

	t.Run("first page stale stays stale when second page is fresh", func(t *testing.T) {
		rig := newFakeRig(t, 0)
		rig.setSearchNote(unitPathA, unitIDA, unitQueryA)
		rig.search.onGet = func(_ context.Context, _ string, _ host.SearchRead, call int) (host.SearchState, error) {
			if call == 1 {
				return host.SearchState{
					Results:       []host.SearchResult{{Path: "A.md", Kind: "note"}},
					NextPageToken: "p2",
					IsStale:       true,
				}, nil
			}
			return host.SearchState{
				Results: []host.SearchResult{{Path: "B.md", Kind: "note"}},
				IsStale: false,
			}, nil
		}

		rec, err := rig.interactive.RunNow(t.Context(), unitVault, unitPathA)
		if err != nil {
			t.Fatal(err)
		}
		if rec.StaleSince == nil {
			t.Error("StaleSince = nil, want stale preserved from first page")
		}
	})

	t.Run("start error returns immediately", func(t *testing.T) {
		rig := newFakeRig(t, 0)
		rig.setSearchNote(unitPathA, unitIDA, unitQueryA)
		wantErr := errors.New("start failed")
		rig.search.startErr = wantErr

		_, err := rig.interactive.RunNow(t.Context(), unitVault, unitPathA)
		if !errors.Is(err, wantErr) {
			t.Errorf("err = %v, want %v", err, wantErr)
		}
	})

	t.Run("get error while IsRunning stops polling loop", func(t *testing.T) {
		rig := newFakeRig(t, 0)
		rig.setSearchNote(unitPathA, unitIDA, unitQueryA)
		wantErr := errors.New("get failed")
		rig.search.onGet = func(_ context.Context, _ string, _ host.SearchRead, call int) (host.SearchState, error) {
			if call != 1 {
				t.Fatal("polling continued after a search error")
			}
			return host.SearchState{IsRunning: true}, wantErr
		}

		_, err := rig.interactive.RunNow(t.Context(), unitVault, unitPathA)
		if !errors.Is(err, wantErr) {
			t.Errorf("err = %v, want %v", err, wantErr)
		}
		if len(rig.search.reads) != 1 {
			t.Errorf("getCalls = %d, want 1", len(rig.search.reads))
		}
	})

	t.Run("errors on first page stop pagination", func(t *testing.T) {
		rig := newFakeRig(t, 0)
		rig.setSearchNote(unitPathA, unitIDA, unitQueryA)
		rig.search.onGet = func(_ context.Context, _ string, _ host.SearchRead, call int) (host.SearchState, error) {
			if call != 1 {
				t.Fatal("pagination continued after a query error")
			}
			return host.SearchState{
				Errors:        []host.SearchProblem{{Line: 1, Column: 1, Message: "bad"}},
				NextPageToken: "p2",
			}, nil
		}

		rec, err := rig.interactive.RunNow(t.Context(), unitVault, unitPathA)
		if err != nil {
			t.Fatal(err)
		}
		if len(rig.search.reads) != 1 || len(rec.Errors) != 1 {
			t.Errorf("reads=%d errors=%+v, want 1 read and 1 error", len(rig.search.reads), rec.Errors)
		}
	})

	t.Run("page 2 error returns error", func(t *testing.T) {
		rig := newFakeRig(t, 0)
		rig.setSearchNote(unitPathA, unitIDA, unitQueryA)
		wantErr := errors.New("page 2 failed")
		rig.search.onGet = func(_ context.Context, _ string, _ host.SearchRead, call int) (host.SearchState, error) {
			if call == 1 {
				return host.SearchState{NextPageToken: "p2"}, nil
			}
			return host.SearchState{}, wantErr
		}

		_, err := rig.interactive.RunNow(t.Context(), unitVault, unitPathA)
		if !errors.Is(err, wantErr) {
			t.Errorf("err = %v, want %v", err, wantErr)
		}
	})

	t.Run("delete search error is logged", func(t *testing.T) {
		rig := newFakeRig(t, 0)
		rig.setSearchNote(unitPathA, unitIDA, unitQueryA)
		rig.search.deleteErr = errors.New("delete failed")

		if _, err := rig.interactive.RunNow(t.Context(), unitVault, unitPathA); err != nil {
			t.Fatal(err)
		}
		if msgs := rig.log.getMessages(); !slices.Contains(msgs, "saved search: remove a search") {
			t.Errorf("logs = %v, want remove-a-search debug message", msgs)
		}
	})
}

func TestRunNotifiesWatchersOnBegin(t *testing.T) {
	rig := newFakeRig(t, 0)
	rig.setSearchNote(unitPathA, unitIDA, unitQueryA)
	staleAt := getUnitTime().Add(-time.Minute)
	rec := newEmptyRecord(unitPathA)
	rec.QueryHash = resultcache.HashText(unitQueryA)
	rec.ComputedAt = getUnitTime().Add(-2 * time.Minute)
	rec.StaleSince = &staleAt
	rig.setRecord(unitIDA+".json", rec)

	changes, stop := rig.view.Watch(unitVault, unitPathA)
	defer stop()

	rig.interactive.StartRunIfDue(t.Context(), unitVault, unitPathA)
	rig.interactive.Wait()
	if len(changes) != 2 {
		t.Fatalf("watch received %d changes, want the start and the write", len(changes))
	}
	first, second := <-changes, <-changes
	if !first.IsRunning || second.IsRunning || second.ComputedAt.IsZero() {
		t.Errorf("changes = (%+v, %+v), want running start then completed write", first, second)
	}
}

func TestRunBegunResultAndErrors(t *testing.T) {
	t.Run("notes read error records failure using lookup ID", func(t *testing.T) {
		rig := newFakeRig(t, 0)
		rig.lookup.refs[unitPathA] = domain.NoteRef{ID: unitIDA}
		readErr := errors.New("read failed")
		rig.notes.readErrs[unitPathA] = readErr

		written, err := rig.interactive.RunNow(t.Context(), unitVault, unitPathA)
		if !errors.Is(err, readErr) {
			t.Fatalf("err = %v, want %v", err, readErr)
		}
		if written.Failure != readErr.Error() || written.FailedAt == nil {
			t.Errorf("written = %+v, want failure recorded", written)
		}
		if stored, ok := rig.readRecord(unitIDA + ".json"); !ok || stored.Failure != readErr.Error() {
			t.Errorf("stored by ID = (%+v, %v), want failure stored under ID", stored, ok)
		}
	})

	t.Run("notes read error falls back to path hash when lookup fails", func(t *testing.T) {
		rig := newFakeRig(t, 0)
		rig.lookup.err = errors.New("lookup failed")
		rig.lookup.refs[unitPathA] = domain.NoteRef{ID: unitIDA}
		readErr := errors.New("read failed")
		rig.notes.readErrs[unitPathA] = readErr

		_, err := rig.interactive.RunNow(t.Context(), unitVault, unitPathA)
		if !errors.Is(err, readErr) {
			t.Fatalf("err = %v, want %v", err, readErr)
		}
		fallbackName := resultcache.GetFileName("", unitPathA)
		if stored, ok := rig.readRecord(fallbackName); !ok || stored.Failure != readErr.Error() {
			t.Errorf("stored by fallback %s = (%+v, %v), want failure", fallbackName, stored, ok)
		}
		rig.lookup.err = nil
		if _, err := rig.interactive.RunNow(t.Context(), unitVault, unitPathA); !errors.Is(err, readErr) {
			t.Fatal(err)
		}
		if stored, ok := rig.readRecord(unitIDA + ".json"); !ok || stored.Failure != readErr.Error() {
			t.Errorf("stored by ID = (%+v, %v), want the failure under the known ID", stored, ok)
		}
	})

	t.Run("note problems return written record and propagate store errors", func(t *testing.T) {
		rig := newFakeRig(t, 0)
		rig.notes.files[unitPathA] = []byte("---\nid: " + unitIDA + "\ntype: search\n---\nNo block.\n")

		written, err := rig.interactive.RunNow(t.Context(), unitVault, unitPathA)
		if err != nil {
			t.Fatal(err)
		}
		if len(written.Errors) != 1 || written.Path != unitPathA || written.Failure != failureProblems || written.Floor != 0 {
			t.Errorf("written = %+v, want note problem, path, failureProblems, floor=0", written)
		}

		readErr := errors.New("store read failed")
		rig.store.readErr = readErr
		if _, err := rig.interactive.RunNow(t.Context(), unitVault, unitPathA); !errors.Is(err, readErr) {
			t.Errorf("err on store read failure = %v, want %v", err, readErr)
		}
		rig.store.readErr = nil

		writeErr := errors.New("store write failed")
		rig.store.writeErr = writeErr
		if _, err := rig.interactive.RunNow(t.Context(), unitVault, unitPathA); !errors.Is(err, writeErr) {
			t.Errorf("err on store write failure = %v, want %v", err, writeErr)
		}
	})

	t.Run("search error returns written failure record", func(t *testing.T) {
		rig := newFakeRig(t, 0)
		rig.setSearchNote(unitPathA, unitIDA, unitQueryA)
		searchErr := errors.New("search crashed")
		rig.search.startErr = searchErr

		written, err := rig.interactive.RunNow(t.Context(), unitVault, unitPathA)
		if !errors.Is(err, searchErr) {
			t.Fatalf("err = %v, want %v", err, searchErr)
		}
		if written.Failure != searchErr.Error() || written.Path != unitPathA {
			t.Errorf("written = %+v, want failure and path", written)
		}
	})

	t.Run("search problems return written record and propagate write error", func(t *testing.T) {
		rig := newFakeRig(t, 0)
		rig.setSearchNote(unitPathA, unitIDA, unitQueryA)
		rig.search.onGet = func(_ context.Context, _ string, _ host.SearchRead, _ int) (host.SearchState, error) {
			return host.SearchState{Errors: []host.SearchProblem{{Line: 1, Column: 2, Message: "bad token"}}}, nil
		}

		written, err := rig.interactive.RunNow(t.Context(), unitVault, unitPathA)
		if err != nil {
			t.Fatal(err)
		}
		if len(written.Errors) != 1 || written.Failure != failureProblems {
			t.Errorf("written = %+v, want 1 error and failureProblems", written)
		}

		writeErr := errors.New("write failed")
		rig.store.writeErr = writeErr
		if _, err := rig.interactive.RunNow(t.Context(), unitVault, unitPathA); !errors.Is(err, writeErr) {
			t.Errorf("err on write failure = %v, want %v", err, writeErr)
		}
	})

	t.Run("good search propagates store write error", func(t *testing.T) {
		rig := newFakeRig(t, 0)
		rig.setSearchNote(unitPathA, unitIDA, unitQueryA)
		rig.search.startErr = errors.New("search failed")
		if err := rig.batch.RunDue(t.Context(), unitVault); !errors.Is(err, rig.search.startErr) {
			t.Fatal(err)
		}
		rig.search.startErr = nil
		writeErr := errors.New("write failed")
		rig.store.writeErr = writeErr

		if _, err := rig.interactive.RunNow(t.Context(), unitVault, unitPathA); !errors.Is(err, writeErr) {
			t.Errorf("err = %v, want %v", err, writeErr)
		}
		if len(rig.tasks.finished) != 0 {
			t.Errorf("finished tasks = %v, want the failure retained until the record is saved", rig.tasks.finished)
		}
	})
}

func TestInteractiveRecoveryLogsAnErrorFinishingTheRefresh(t *testing.T) {
	rig := newFakeRig(t, 0)
	rig.setSearchNote(unitPathA, unitIDA, unitQueryA)
	rig.search.startErr = errors.New("search failed")
	if err := rig.batch.RunDue(t.Context(), unitVault); !errors.Is(err, rig.search.startErr) {
		t.Fatal(err)
	}
	rig.search.startErr = nil
	rig.tasks.finishErr = errors.New("task list unavailable")
	if _, err := rig.interactive.RunNow(t.Context(), unitVault, unitPathA); err != nil {
		t.Fatal(err)
	}
	if messages := rig.log.getMessages(); !slices.Contains(messages, "saved search: clear the failed refresh") {
		t.Errorf("logs = %v, want the error finishing the refresh", messages)
	}
}

func TestEachIndexChangeAdvancesTheVaultGeneration(t *testing.T) {
	rig := newFakeRig(t, 0)
	before := rig.runs.records.getGeneration(unitVault)
	if err := rig.batch.MarkStale(t.Context(), unitVault); err != nil {
		t.Fatal(err)
	}
	if got := rig.runs.records.getGeneration(unitVault); got != before+1 {
		t.Errorf("generation after invalidation = %d, want %d", got, before+1)
	}
}

func TestRecordFailureBranches(t *testing.T) {
	now := getUnitTime()

	t.Run("canceled context writes nothing", func(t *testing.T) {
		rig := newFakeRig(t, 0)
		rig.setSearchNote(unitPathA, unitIDA, unitQueryA)
		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		rec := rig.runs.recordFailure(ctx, rig.interactive.newInteractiveJob(unitVault, unitPathA), unitIDA+".json", errors.New("boom"))
		if rec.Failure != "" || len(rig.store.files) != 0 {
			t.Errorf("rec=%+v files=%d, want nothing written on canceled ctx", rec, len(rig.store.files))
		}
	})

	t.Run("not exist failure writes nothing", func(t *testing.T) {
		rig := newFakeRig(t, 0)
		rec := rig.runs.recordFailure(t.Context(), rig.interactive.newInteractiveJob(unitVault, unitPathA), unitIDA+".json", host.ErrNotExist)
		if rec.Failure != "" || len(rig.store.files) != 0 {
			t.Errorf("rec=%+v files=%d, want nothing written on ErrNotExist", rec, len(rig.store.files))
		}
	})

	t.Run("canceled search with a live parent writes nothing", func(t *testing.T) {
		rig := newFakeRig(t, 0)
		rig.setSearchNote(unitPathA, unitIDA, unitQueryA)
		rig.search.startErr = context.Canceled
		record, err := rig.interactive.RunNow(t.Context(), unitVault, unitPathA)
		if !errors.Is(err, context.Canceled) || record.Failure != "" || len(rig.store.files) != 0 {
			t.Errorf("record = %+v, err = %v, files = %d, want cancellation without a cache write", record, err, len(rig.store.files))
		}
	})

	t.Run("store read error returns empty record", func(t *testing.T) {
		rig := newFakeRig(t, 0)
		rig.store.readErr = errors.New("store read error")
		rec := rig.runs.recordFailure(t.Context(), rig.interactive.newInteractiveJob(unitVault, unitPathA), unitIDA+".json", errors.New("boom"))
		if rec.Failure != "" {
			t.Errorf("rec = %+v, want empty record on store read error", rec)
		}
	})

	t.Run("uncomputed record is reset so old errors are cleared", func(t *testing.T) {
		rig := newFakeRig(t, 0)
		old := newEmptyRecord(unitPathA)
		old.Errors = []resultcache.Problem{{Line: 1, Column: 1, Message: "old"}}
		rig.setRecord(unitIDA+".json", old)

		rec := rig.runs.recordFailure(t.Context(), rig.interactive.newInteractiveJob(unitVault, unitPathA), unitIDA+".json", errors.New("boom"))
		if len(rec.Errors) != 0 || rec.Path != unitPathA || rec.StaleSince == nil || !rec.StaleSince.Equal(now) {
			t.Errorf("rec = %+v, want reset record with stale set to now", rec)
		}
	})

	t.Run("computed record sets StaleSince if nil and preserves it if set", func(t *testing.T) {
		rig := newFakeRig(t, 0)
		good := newEmptyRecord(unitPathA)
		good.ComputedAt = now.Add(-time.Hour)
		good.Results = []resultcache.Result{{Path: "Harbor.md"}}
		rig.setRecord(unitIDA+".json", good)

		first := rig.runs.recordFailure(t.Context(), rig.interactive.newInteractiveJob(unitVault, unitPathA), unitIDA+".json", errors.New("first"))
		if first.StaleSince == nil || !first.StaleSince.Equal(now) {
			t.Fatalf("first StaleSince = %v, want %v", first.StaleSince, now)
		}

		rig.clock.advance(5 * time.Minute)
		second := rig.runs.recordFailure(t.Context(), rig.interactive.newInteractiveJob(unitVault, unitPathA), unitIDA+".json", errors.New("second"))
		if second.StaleSince == nil || !second.StaleSince.Equal(now) {
			t.Errorf("second StaleSince = %v, want preserved %v", second.StaleSince, now)
		}
		if len(second.Results) != 1 || second.Results[0].Path != "Harbor.md" {
			t.Errorf("results after the second failure = %v, want the last good results", second.Results)
		}
	})

	t.Run("store write error returns empty record", func(t *testing.T) {
		rig := newFakeRig(t, 0)
		rig.store.writeErr = errors.New("write error")
		rec := rig.runs.recordFailure(t.Context(), rig.interactive.newInteractiveJob(unitVault, unitPathA), unitIDA+".json", errors.New("boom"))
		if rec.Failure != "" {
			t.Errorf("rec = %+v, want empty record on store write error", rec)
		}
	})
}

func TestWriteRecordReturnsEncodeErrorOnNaN(t *testing.T) {
	store := &fakeStore{files: map[string][]byte{}}
	if err := writeRecord(t.Context(), Vault{Store: store, Records: recordjson.Codec{}}, "nan.json", resultcache.Record{Floor: math.NaN()}); err == nil {
		t.Error("writeRecord(NaN) = nil, want JSON encode error")
	}
}

func TestNewRecordWarningsAndNewPlace(t *testing.T) {
	rec := newRecord(unitPathA, target{queryHash: "h"}, found{
		state: host.SearchState{Warnings: []host.SearchWarning{{Message: "searchQuery.tooManyPassages", Params: map[string]string{"count": "100"}}}},
	}, getUnitTime())
	if len(rec.Warnings) != 1 || rec.Warnings[0].Message != "searchQuery.tooManyPassages" || rec.Warnings[0].Params["count"] != "100" {
		t.Errorf("Warnings = %v, want searchQuery.tooManyPassages of 100", rec.Warnings)
	}

	if got := newPlace(host.SearchResult{Selector: ""}); got != nil {
		t.Errorf("newPlace(empty) = %+v, want nil", got)
	}

	epub := newPlace(host.SearchResult{Selector: `{"cfi":"/6/4!/4/2"}`, PlaceLabel: "Chapter 2"})
	if epub == nil || epub.CFI != "/6/4!/4/2" || epub.Chapter != "Chapter 2" {
		t.Errorf("epub place = %+v, want CFI and Chapter", epub)
	}

	pdf := newPlace(host.SearchResult{Selector: `{"page":7}`, PlaceLabel: "p. 7"})
	if pdf == nil || pdf.Page != 7 || pdf.Chapter != "" {
		t.Errorf("pdf place = %+v, want Page=7 and empty Chapter", pdf)
	}

	oneT := newPlace(host.SearchResult{Selector: `{"t":[12.5]}`})
	if oneT == nil || oneT.PositionSeconds == nil || *oneT.PositionSeconds != 12.5 || oneT.EndSeconds != nil {
		t.Errorf("oneT place = %+v, want PositionSeconds=12.5 and nil EndSeconds", oneT)
	}

	twoT := newPlace(host.SearchResult{Selector: `{"t":[12.5,45.0]}`})
	if twoT == nil || twoT.PositionSeconds == nil || *twoT.PositionSeconds != 12.5 || twoT.EndSeconds == nil || *twoT.EndSeconds != 45.0 {
		t.Errorf("twoT place = %+v, want PositionSeconds=12.5 and EndSeconds=45.0", twoT)
	}

}
