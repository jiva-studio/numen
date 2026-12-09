package deletions_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/deletions"
)

type failingPendingStore struct {
	state     *transfer.PausedRemovals
	readErr   error
	writeErr  error
	deleteErr error
}

func (s *failingPendingStore) ReadPending(context.Context, domain.VaultID) (*transfer.PausedRemovals, error) {
	if s.readErr != nil {
		return nil, s.readErr
	}
	return s.state, nil
}

func (s *failingPendingStore) WritePending(_ context.Context, _ domain.VaultID, state transfer.PausedRemovals) error {
	if s.writeErr != nil {
		return s.writeErr
	}
	copied := state
	s.state = &copied
	return nil
}

func (s *failingPendingStore) DeletePending(context.Context, domain.VaultID) error {
	if s.deleteErr != nil {
		return s.deleteErr
	}
	s.state = nil
	return nil
}

type failingHealth struct {
	reportErr error
	clearErr  error
}

func (h *failingHealth) Report(context.Context, health.Item) error { return h.reportErr }
func (h *failingHealth) Clear(context.Context, string) error       { return h.clearErr }

func answered(direction transfer.Direction, choice transfer.Choice, files []transfer.Removal, givenAt time.Time) *transfer.PausedRemovals {
	return &transfer.PausedRemovals{
		ID: "pause-1", Direction: direction, Files: files, Tracked: 10, CreatedAt: givenAt, Answer: &transfer.Answer{Choice: choice, GivenAt: givenAt},
	}
}

func TestGuardDeletions_PropagatesStoreAndHealthErrors(t *testing.T) {
	now := time.Date(2026, 11, 23, 10, 0, 0, 0, time.UTC)
	files := removals(6)
	input := transfer.GuardInput{Vault: vaultID, Direction: transfer.DirectionSend, Candidates: files, Tracked: 10}
	sentinel := errors.New("boom")

	for name, deps := range map[string]deletions.Deps{
		"read pending error":  {Pending: &failingPendingStore{readErr: sentinel}, Health: &failingHealth{}, Clock: fixedClock{now: now}},
		"write pending error": {Pending: &failingPendingStore{writeErr: sentinel}, Health: &failingHealth{}, Clock: fixedClock{now: now}},
		"report health error": {Pending: &failingPendingStore{}, Health: &failingHealth{reportErr: sentinel}, Clock: fixedClock{now: now}},
		"drop the carried out answer error": {
			Pending: &failingPendingStore{state: answered(transfer.DirectionSend, transfer.ChoiceKeep, removals(3), now), deleteErr: sentinel},
			Health:  &failingHealth{}, Clock: fixedClock{now: now},
		},
	} {
		t.Run(name, func(t *testing.T) {
			candidates := input
			if name == "drop the carried out answer error" {
				candidates.Candidates = nil
			}
			v, err := deletions.NewGuardDeletions(deps).Execute(t.Context(), candidates)
			if v != 0 || !errors.Is(err, sentinel) {
				t.Fatalf("got (%v, %v), want (0, %v)", v, err, sentinel)
			}
		})
	}
}

func TestGuardDeletions_ChecksThresholdLifetimeSingleCandidateAndRemovalIdentity(t *testing.T) {
	base := time.Date(2026, 11, 23, 10, 0, 0, 0, time.UTC)

	t.Run("30 of 99 tracked exceeds 30 percent threshold and pauses", func(t *testing.T) {
		g := deletions.NewGuardDeletions(deletions.Deps{Pending: &failingPendingStore{}, Health: &failingHealth{}, Clock: fixedClock{now: base}})
		v, err := g.Execute(t.Context(), transfer.GuardInput{Vault: vaultID, Direction: transfer.DirectionSend, Candidates: removals(30), Tracked: 99})
		if err != nil || v != transfer.Pause {
			t.Fatalf("got (%v, %v), want (Pause, nil)", v, err)
		}
	})

	t.Run("single candidate still takes the keep answer", func(t *testing.T) {
		one := []transfer.Removal{{FileID: []byte{1}, Path: "a.md", BaseHash: "h1", RevID: []byte{9}}}
		g := deletions.NewGuardDeletions(deletions.Deps{
			Pending: &failingPendingStore{state: answered(transfer.DirectionSend, transfer.ChoiceKeep, one, base)}, Health: &failingHealth{}, Clock: fixedClock{now: base},
		})
		v, err := g.Execute(t.Context(), transfer.GuardInput{Vault: vaultID, Direction: transfer.DirectionSend, Candidates: one, Tracked: 10})
		if err != nil || v != transfer.Keep {
			t.Fatalf("got (%v, %v), want (Keep, nil)", v, err)
		}
	})

	t.Run("answer valid at exact 24h boundary and expired 1s later", func(t *testing.T) {
		files := removals(6)
		for at, want := range map[time.Duration]transfer.Verdict{24 * time.Hour: transfer.Keep, 24*time.Hour + time.Second: transfer.Pause} {
			g := deletions.NewGuardDeletions(deletions.Deps{
				Pending: &failingPendingStore{state: answered(transfer.DirectionSend, transfer.ChoiceKeep, files, base)}, Health: &failingHealth{}, Clock: fixedClock{now: base.Add(at)},
			})
			v, err := g.Execute(t.Context(), transfer.GuardInput{Vault: vaultID, Direction: transfer.DirectionSend, Candidates: files, Tracked: 10})
			if err != nil || v != want {
				t.Fatalf("after %s = (%v, %v), want (%v, nil)", at, v, err, want)
			}
		}
	})

	t.Run("candidate mismatch on FileID Path or RevID is not covered", func(t *testing.T) {
		shown := make([]transfer.Removal, 6)
		for i := range shown {
			shown[i] = transfer.Removal{FileID: []byte{byte(i + 1)}, Path: "notes/f.md", BaseHash: "h", RevID: []byte{byte(i + 10)}}
		}
		cases := map[string]func([]transfer.Removal){
			"different FileID": func(c []transfer.Removal) { c[0].FileID = []byte{99} },
			"different Path":   func(c []transfer.Removal) { c[0].Path = "notes/other.md" },
			"different RevID":  func(c []transfer.Removal) { c[0].RevID = []byte{99} },
		}
		for name, mutate := range cases {
			t.Run(name, func(t *testing.T) {
				candidates := append([]transfer.Removal(nil), shown...)
				mutate(candidates)
				g := deletions.NewGuardDeletions(deletions.Deps{
					Pending: &failingPendingStore{state: answered(transfer.DirectionSend, transfer.ChoiceKeep, shown, base)}, Health: &failingHealth{}, Clock: fixedClock{now: base},
				})
				v, err := g.Execute(t.Context(), transfer.GuardInput{Vault: vaultID, Direction: transfer.DirectionSend, Candidates: candidates, Tracked: 10})
				if err != nil || v != transfer.Pause {
					t.Fatalf("%s: got (%v, %v), want (Pause, nil)", name, v, err)
				}
			})
		}
	})
}

func TestResolveDeletions_PropagatesStoreAndHealthErrors(t *testing.T) {
	now := time.Date(2026, 11, 23, 10, 0, 0, 0, time.UTC)
	pending := func() *transfer.PausedRemovals {
		return &transfer.PausedRemovals{ID: "pause-1", Direction: transfer.DirectionSend, Files: removals(6), Tracked: 10, CreatedAt: now, Answer: nil}
	}
	sentinel := errors.New("storage failure")

	for name, deps := range map[string]deletions.Deps{
		"read pending error": {Pending: &failingPendingStore{readErr: sentinel}, Health: &failingHealth{}, Clock: fixedClock{now: now}},
		"write answer error": {Pending: &failingPendingStore{state: pending(), writeErr: sentinel}, Health: &failingHealth{}, Clock: fixedClock{now: now}},
		"clear health error": {Pending: &failingPendingStore{state: pending()}, Health: &failingHealth{clearErr: sentinel}, Clock: fixedClock{now: now}},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := deletions.NewResolveDeletions(deps).Execute(t.Context(), vaultID, "pause-1", transfer.ChoiceKeep); !errors.Is(err, sentinel) {
				t.Fatalf("err = %v, want %v", err, sentinel)
			}
		})
	}
}
