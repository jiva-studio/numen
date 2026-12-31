package refresh

import (
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/domain/resultcache"
	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/internal/adapter/recordjson"
	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/searchnote"
)

func TestReadStateReturnsErrorsForReadNonSearchAndStoreFailure(t *testing.T) {
	t.Run("notes read error", func(t *testing.T) {
		rig := newFakeRig(t, 10)
		wantErr := errors.New("disk read failed")
		rig.notes.readErrs[unitPathA] = wantErr

		_, err := rig.view.ReadState(t.Context(), unitVault, unitPathA)
		if !errors.Is(err, wantErr) {
			t.Errorf("ReadState err = %v, want %v", err, wantErr)
		}
	})

	t.Run("not a search note", func(t *testing.T) {
		rig := newFakeRig(t, 10)
		rig.notes.files[unitPathA] = []byte("---\ntype: deck\n---\nHello.\n")

		_, err := rig.view.ReadState(t.Context(), unitVault, unitPathA)
		if !errors.Is(err, searchnote.ErrNotASearch) {
			t.Errorf("ReadState err = %v, want ErrNotASearch", err)
		}
	})

	t.Run("store read error", func(t *testing.T) {
		rig := newFakeRig(t, 10)
		rig.setSearchNote(unitPathA, unitIDA, unitQueryA)
		wantErr := errors.New("store unreadable")
		rig.store.readErr = wantErr

		_, err := rig.view.ReadState(t.Context(), unitVault, unitPathA)
		if !errors.Is(err, wantErr) {
			t.Errorf("ReadState err = %v, want %v", err, wantErr)
		}
	})
}

func TestReadStateSelectsProblemsAndStaleFlag(t *testing.T) {
	now := getUnitTime()
	staleAt := now.Add(time.Minute)

	t.Run("no record is stale with no problems", func(t *testing.T) {
		rig := newFakeRig(t, 10)
		rig.setSearchNote(unitPathA, unitIDA, unitQueryA)

		state, err := rig.view.ReadState(t.Context(), unitVault, unitPathA)
		if err != nil {
			t.Fatal(err)
		}
		if state.HasRecord || !state.IsStale || len(state.Problems) != 0 {
			t.Errorf("state = %+v, want HasRecord=false, IsStale=true, no problems", state)
		}
	})

	t.Run("fresh record is not stale and exposes record errors", func(t *testing.T) {
		rig := newFakeRig(t, 10)
		rig.setSearchNote(unitPathA, unitIDA, unitQueryA)
		rec := newEmptyRecord(unitPathA)
		rec.QueryHash = resultcache.HashText(unitQueryA)
		rec.ComputedAt = now
		rec.Errors = []resultcache.Problem{{Line: 1, Column: 3, Message: "bad syntax"}}
		rig.setRecord(unitIDA+".json", rec)

		state, err := rig.view.ReadState(t.Context(), unitVault, unitPathA)
		if err != nil {
			t.Fatal(err)
		}
		if !state.HasRecord || state.IsStale {
			t.Errorf("state = %+v, want HasRecord=true, IsStale=false", state)
		}
		if len(state.Problems) != 1 || state.Problems[0].Message != "bad syntax" {
			t.Errorf("problems = %+v, want record errors", state.Problems)
		}
	})

	t.Run("stale record is marked stale", func(t *testing.T) {
		rig := newFakeRig(t, 10)
		rig.setSearchNote(unitPathA, unitIDA, unitQueryA)
		rec := newEmptyRecord(unitPathA)
		rec.QueryHash = resultcache.HashText(unitQueryA)
		rec.ComputedAt = now
		rec.StaleSince = &staleAt
		rig.setRecord(unitIDA+".json", rec)

		state, err := rig.view.ReadState(t.Context(), unitVault, unitPathA)
		if err != nil {
			t.Fatal(err)
		}
		if !state.HasRecord || !state.IsStale {
			t.Errorf("state = %+v, want HasRecord=true, IsStale=true", state)
		}
	})

	t.Run("changed query is stale and drops old record errors", func(t *testing.T) {
		rig := newFakeRig(t, 10)
		rig.setSearchNote(unitPathA, unitIDA, unitQueryB)
		rec := newEmptyRecord(unitPathA)
		rec.QueryHash = resultcache.HashText(unitQueryA)
		rec.ComputedAt = now
		rec.Errors = []resultcache.Problem{{Line: 1, Column: 1, Message: "old error"}}
		rig.setRecord(unitIDA+".json", rec)

		state, err := rig.view.ReadState(t.Context(), unitVault, unitPathA)
		if err != nil {
			t.Fatal(err)
		}
		if !state.IsStale || len(state.Problems) != 0 {
			t.Errorf("state = %+v, want IsStale=true and no old record errors", state)
		}
	})

	t.Run("a changed query alone makes the cached results stale", func(t *testing.T) {
		rig := newFakeRig(t, 10)
		rig.setSearchNote(unitPathA, unitIDA, unitQueryB)
		rec := newEmptyRecord(unitPathA)
		rec.QueryHash = resultcache.HashText(unitQueryA)
		rec.ComputedAt = now
		rig.setRecord(unitIDA+".json", rec)
		state, err := rig.view.ReadState(t.Context(), unitVault, unitPathA)
		if err != nil || !state.IsStale || !state.HasRecord {
			t.Errorf("state = %+v, err = %v, want stale results from the previous query", state, err)
		}
	})

	t.Run("note problems override record errors and zero end position", func(t *testing.T) {
		rig := newFakeRig(t, 10)
		rig.notes.files[unitPathA] = []byte("---\nid: " + unitIDA + "\ntype: search\n---\nNo block.\n")
		rec := newEmptyRecord(unitPathA)
		rec.QueryHash = resultcache.HashText("")
		rec.ComputedAt = now
		rec.Errors = []resultcache.Problem{{Line: 2, Column: 4, Message: "record error"}}
		rig.setRecord(unitIDA+".json", rec)

		state, err := rig.view.ReadState(t.Context(), unitVault, unitPathA)
		if err != nil {
			t.Fatal(err)
		}
		if len(state.Problems) != 1 || state.Problems[0].Message != "problem.noBlock" {
			t.Fatalf("problems = %+v, want note problem", state.Problems)
		}
		if state.Problems[0].EndLine != 0 || state.Problems[0].EndColumn != 0 {
			t.Errorf("problem = %+v, want EndLine=0, EndColumn=0", state.Problems[0])
		}
	})
}

func TestGetLastRunAndGetRunTimeBoundaries(t *testing.T) {
	base := getUnitTime()
	earlier := base.Add(-5 * time.Minute)

	rec := resultcache.Record{ComputedAt: base, FailedAt: &earlier}
	if got := getLastRun(rec); !got.Equal(base) {
		t.Errorf("getLastRun = %v, want ComputedAt %v when FailedAt is earlier", got, base)
	}

	// Watched with nil StaleSince uses getLastRun + staleDebounce.
	watchedNilStale := resultcache.Record{ComputedAt: base}
	if got := getRunTime(watchedNilStale, Settings{RefreshMinutes: 10}, true); !got.Equal(base.Add(staleDebounce)) {
		t.Errorf("getRunTime(nil stale) = %v, want %v", got, base.Add(staleDebounce))
	}

	// Watched with StaleSince before ComputedAt still uses ComputedAt + staleDebounce.
	watchedOldStale := resultcache.Record{ComputedAt: base, StaleSince: &earlier}
	if got := getRunTime(watchedOldStale, Settings{RefreshMinutes: 10}, true); !got.Equal(base.Add(staleDebounce)) {
		t.Errorf("getRunTime(earlier stale) = %v, want %v", got, base.Add(staleDebounce))
	}

	// Watched with RefreshMinutes=0 has cooldownEnd <= debounceEnd, so returns cooldownEnd.
	if got := getRunTime(watchedNilStale, Settings{RefreshMinutes: 0}, true); !got.Equal(base) {
		t.Errorf("getRunTime(0 cooldown) = %v, want cooldownEnd %v", got, base)
	}
}

func TestReadRecordHandlesErrorAndBrokenJSON(t *testing.T) {
	store := &fakeStore{files: map[string][]byte{"broken.json": []byte("{bad json")}}
	_, ok, err := readRecord(t.Context(), Vault{Store: store, Records: recordjson.Codec{}}, "broken.json")
	if err != nil || ok {
		t.Errorf("readRecord(broken) = (ok=%v, err=%v), want (false, nil)", ok, err)
	}

	wantErr := errors.New("io error")
	store.readErr = wantErr
	_, ok, err = readRecord(t.Context(), Vault{Store: store, Records: recordjson.Codec{}}, "broken.json")
	if ok || !errors.Is(err, wantErr) {
		t.Errorf("readRecord(err) = (ok=%v, err=%v), want (false, %v)", ok, err, wantErr)
	}
}
