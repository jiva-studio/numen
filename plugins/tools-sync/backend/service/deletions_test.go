package service_test

import (
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/api"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/service"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/deletions"
)

func newPausedBackend(t *testing.T) (*service.Backend, *world) {
	t.Helper()
	w := newWorld(t)
	w.c.Connect(t, "Test")
	paused := transfer.PausedRemovals{
		ID:        "pause-1",
		Direction: transfer.DirectionSend, Files: []transfer.Removal{{FileID: []byte{1}, Path: "a.pdf"}, {FileID: []byte{2}, Path: "b.pdf"}},
		Tracked: 4, CreatedAt: time.Date(2026, 11, 23, 12, 0, 0, 0, time.UTC),
	}
	if err := w.c.State.WritePending(t.Context(), "Test", paused); err != nil {
		t.Fatal(err)
	}
	backend := service.NewBackend(w.c.SyncDeps()).WithDeletions(w.c.State, w.c.WireDeps().Deletions.NewResolveDeletions())
	return backend, w
}

func TestListVaults_ShowsTheRemovalsOfAVaultThatWaitForAnAnswer(t *testing.T) {
	backend, _ := newPausedBackend(t)

	vaults := listVaults(t, backend)

	want := api.PausedDeletions{ID: "pause-1", Count: 2, Tracked: 4, Direction: "send"}
	if len(vaults) != 1 || vaults[0].PausedDeletions == nil || *vaults[0].PausedDeletions != want {
		t.Errorf("vaults = %+v, want the vault with paused deletions %+v", vaults, want)
	}
}

func TestListVaults_ShowsNoPauseForAVaultWhoseRemovalsDoNotWait(t *testing.T) {
	w := newWorld(t)
	w.c.Connect(t, "Test")
	backend := service.NewBackend(w.c.SyncDeps()).WithDeletions(w.c.State, w.c.WireDeps().Deletions.NewResolveDeletions())

	vaults := listVaults(t, backend)

	if len(vaults) != 1 || vaults[0].PausedDeletions != nil {
		t.Errorf("vaults = %+v, want no paused deletions", vaults)
	}
}

func TestResolveDeletions_AcceptsTheAnswerOfThePersonAndClearsThePause(t *testing.T) {
	backend, w := newPausedBackend(t)

	if _, err := backend.Vaults.ResolveDeletions(t.Context(), api.ResolveDeletionsRequest{VaultID: "Test", PauseID: "pause-1", Choice: "keep"}); err != nil {
		t.Fatal(err)
	}

	if vaults := listVaults(t, backend); vaults[0].PausedDeletions != nil {
		t.Errorf("paused deletions = %+v after the answer, want none", vaults[0].PausedDeletions)
	}
	kept, err := w.c.State.ReadPending(t.Context(), "Test")
	if err != nil || kept == nil || kept.Answer == nil || kept.Answer.Choice != transfer.ChoiceKeep || kept.Direction != transfer.DirectionSend {
		t.Errorf("kept = %+v (%v), want keep for the send, kept for the next pass", kept, err)
	}
	if isPaused, err := w.c.State.HasPending(t.Context(), "Test"); err != nil || isPaused {
		t.Errorf("paused = %v (%v), want an answered pause to let the pass run", isPaused, err)
	}
}

func TestResolveDeletions_RefusesAnUnknownChoiceAnotherPauseAndASecondAnswer(t *testing.T) {
	backend, _ := newPausedBackend(t)

	if _, err := backend.Vaults.ResolveDeletions(t.Context(), api.ResolveDeletionsRequest{VaultID: "Test", PauseID: "pause-1", Choice: "later"}); err == nil {
		t.Error("an unknown choice was taken")
	}
	if _, err := backend.Vaults.ResolveDeletions(t.Context(), api.ResolveDeletionsRequest{VaultID: "Test", PauseID: "pause-0", Choice: "remove"}); !errors.Is(err, deletions.ErrPauseChanged) {
		t.Errorf("an answer for another pause = %v, want ErrPauseChanged", err)
	}
	if vaults := listVaults(t, backend); vaults[0].PausedDeletions == nil {
		t.Error("a refused answer cleared the pause")
	}
	if _, err := backend.Vaults.ResolveDeletions(t.Context(), api.ResolveDeletionsRequest{VaultID: "Test", PauseID: "pause-1", Choice: "remove"}); err != nil {
		t.Fatal(err)
	}
	if _, err := backend.Vaults.ResolveDeletions(t.Context(), api.ResolveDeletionsRequest{VaultID: "Test", PauseID: "pause-1", Choice: "keep"}); !errors.Is(err, deletions.ErrPauseChanged) {
		t.Errorf("a second answer = %v, want ErrPauseChanged", err)
	}
}
