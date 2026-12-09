package service

import (
	"context"
	"math"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/api"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/clock"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/hoststore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/deletions"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/wire/vaultwire"
)

func TestResolveDeletions_AsksForAPassOverTheVaultOnceTheAnswerIsKept(t *testing.T) {
	t.Parallel()
	r := newRuntime(parts{clock: clock.System{}, state: hoststore.New(nil)})
	pending := &pausedStore{paused: map[domain.VaultID]transfer.PausedRemovals{
		"Notes": {ID: "pause-1", Direction: transfer.DirectionApply, Files: []transfer.Removal{{FileID: []byte{1}, Path: "a.md"}}, Tracked: 2},
	}}
	backend := newResolvingBackend(pending)

	if _, err := r.resolveDeletions(t.Context(), backend, api.ResolveDeletionsRequest{VaultID: "Notes", PauseID: "pause-1", Choice: "remove"}); err != nil {
		t.Fatal(err)
	}

	if got := r.wakes.TakeWakes(true).Hinted; got["Notes"] != math.MaxUint64 {
		t.Errorf("hinted vaults = %v, want a pass over Notes whatever its seq", got)
	}
}

func TestResolveDeletions_AsksForNoPassWhenTheAnswerIsRefused(t *testing.T) {
	t.Parallel()
	r := newRuntime(parts{clock: clock.System{}, state: hoststore.New(nil)})
	backend := newResolvingBackend(&pausedStore{paused: map[domain.VaultID]transfer.PausedRemovals{}})

	if _, err := r.resolveDeletions(t.Context(), backend, api.ResolveDeletionsRequest{VaultID: "Notes", PauseID: "pause-1", Choice: "remove"}); err == nil {
		t.Fatal("an answer to no pause was taken")
	}

	if got := r.wakes.TakeWakes(true); len(got.Hinted) != 0 || len(got.Changed) != 0 || got.IsAll {
		t.Errorf("wakes = %+v, want none", got)
	}
}

func newResolvingBackend(pending *pausedStore) *Backend {
	list := vaultwire.NewVaultList(nil, nil)
	list.SetResolver(deletions.NewResolveDeletions(deletions.Deps{Pending: pending, Health: quietHealth{}, Clock: clock.System{}}))
	return &Backend{Vaults: vaultwire.New(list, nil, nil)}
}

type pausedStore struct {
	paused map[domain.VaultID]transfer.PausedRemovals
}

func (s *pausedStore) ReadPending(_ context.Context, id domain.VaultID) (*transfer.PausedRemovals, error) {
	paused, isPaused := s.paused[id]
	if !isPaused {
		return nil, nil
	}
	return &paused, nil
}

func (s *pausedStore) WritePending(_ context.Context, id domain.VaultID, state transfer.PausedRemovals) error {
	s.paused[id] = state
	return nil
}

func (s *pausedStore) DeletePending(_ context.Context, id domain.VaultID) error {
	delete(s.paused, id)
	return nil
}

type quietHealth struct{}

func (quietHealth) Report(context.Context, health.Item) error { return nil }

func (quietHealth) Clear(context.Context, string) error { return nil }
