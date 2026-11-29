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

type failingApprovals struct {
	approval  *transfer.Approval
	readErr   error
	writeErr  error
	deleteErr error
	deleted   bool
}

func (a *failingApprovals) ReadApproval(context.Context, domain.VaultID) (*transfer.Approval, error) {
	if a.readErr != nil {
		return nil, a.readErr
	}
	return a.approval, nil
}

func (a *failingApprovals) WriteApproval(_ context.Context, _ domain.VaultID, approval transfer.Approval) error {
	if a.writeErr != nil {
		return a.writeErr
	}
	copied := approval
	a.approval = &copied
	return nil
}

func (a *failingApprovals) DeleteApproval(context.Context, domain.VaultID) error {
	if a.deleteErr != nil {
		return a.deleteErr
	}
	a.deleted = true
	a.approval = nil
	return nil
}

func TestGuardDeletions_PropagatesStoreHealthAndApprovalErrors(t *testing.T) {
	now := time.Date(2026, 11, 23, 10, 0, 0, 0, time.UTC)
	files := removals(6)
	input := transfer.GuardInput{Vault: vaultID, Direction: transfer.DirectionSend, Candidates: files, Tracked: 10}
	sentinel := errors.New("boom")

	t.Run("read pending error", func(t *testing.T) {
		g := deletions.NewGuardDeletions(deletions.Deps{
			Pending: &failingPendingStore{readErr: sentinel},
			Health:  &failingHealth{},
			Clock:   fixedClock{now: now},
		})
		v, err := g.Execute(t.Context(), input)
		if v != 0 || !errors.Is(err, sentinel) {
			t.Fatalf("got (%v, %v), want (0, %v)", v, err, sentinel)
		}
	})

	t.Run("write pending error", func(t *testing.T) {
		g := deletions.NewGuardDeletions(deletions.Deps{
			Pending: &failingPendingStore{writeErr: sentinel},
			Health:  &failingHealth{},
			Clock:   fixedClock{now: now},
		})
		v, err := g.Execute(t.Context(), input)
		if v != 0 || !errors.Is(err, sentinel) {
			t.Fatalf("got (%v, %v), want (0, %v)", v, err, sentinel)
		}
	})

	t.Run("report health error", func(t *testing.T) {
		g := deletions.NewGuardDeletions(deletions.Deps{
			Pending: &failingPendingStore{},
			Health:  &failingHealth{reportErr: sentinel},
			Clock:   fixedClock{now: now},
		})
		v, err := g.Execute(t.Context(), input)
		if v != 0 || !errors.Is(err, sentinel) {
			t.Fatalf("got (%v, %v), want (0, %v)", v, err, sentinel)
		}
	})

	t.Run("read approval error on non-empty candidates", func(t *testing.T) {
		g := deletions.NewGuardDeletions(deletions.Deps{
			Pending:   &failingPendingStore{},
			Approvals: &failingApprovals{readErr: sentinel},
			Health:    &failingHealth{},
			Clock:     fixedClock{now: now},
		})
		v, err := g.Execute(t.Context(), input)
		if v != 0 || !errors.Is(err, sentinel) {
			t.Fatalf("got (%v, %v), want (0, %v)", v, err, sentinel)
		}
	})

	t.Run("delete approval error on non-empty candidates", func(t *testing.T) {
		app := &transfer.Approval{Direction: transfer.DirectionSend, Choice: transfer.ChoiceKeep, Files: files, GivenAt: now}
		g := deletions.NewGuardDeletions(deletions.Deps{
			Pending:   &failingPendingStore{},
			Approvals: &failingApprovals{approval: app, deleteErr: sentinel},
			Health:    &failingHealth{},
			Clock:     fixedClock{now: now},
		})
		v, err := g.Execute(t.Context(), input)
		if v != 0 || !errors.Is(err, sentinel) {
			t.Fatalf("got (%v, %v), want (0, %v)", v, err, sentinel)
		}
	})

	t.Run("drop approval on zero candidates handles nil and errors", func(t *testing.T) {
		emptyInput := transfer.GuardInput{Vault: vaultID, Direction: transfer.DirectionSend, Candidates: nil, Tracked: 10}

		gNil := deletions.NewGuardDeletions(deletions.Deps{
			Pending:   &failingPendingStore{},
			Approvals: &failingApprovals{approval: nil},
			Health:    &failingHealth{},
			Clock:     fixedClock{now: now},
		})
		if v, err := gNil.Execute(t.Context(), emptyInput); err != nil || v != transfer.Go {
			t.Fatalf("nil approval drop = (%v, %v), want (Go, nil)", v, err)
		}

		app := &transfer.Approval{Direction: transfer.DirectionSend, Choice: transfer.ChoiceKeep, Files: files, GivenAt: now}
		approvals := &failingApprovals{approval: app}
		gDrop := deletions.NewGuardDeletions(deletions.Deps{
			Pending:   &failingPendingStore{},
			Approvals: approvals,
			Health:    &failingHealth{},
			Clock:     fixedClock{now: now},
		})
		if v, err := gDrop.Execute(t.Context(), emptyInput); err != nil || v != transfer.Go {
			t.Fatalf("drop = (%v, %v), want (Go, nil)", v, err)
		}
		if !approvals.deleted {
			t.Fatal("expected approval to be deleted when candidates are empty")
		}

		gReadErr := deletions.NewGuardDeletions(deletions.Deps{
			Pending:   &failingPendingStore{},
			Approvals: &failingApprovals{readErr: sentinel},
			Health:    &failingHealth{},
			Clock:     fixedClock{now: now},
		})
		if _, err := gReadErr.Execute(t.Context(), emptyInput); !errors.Is(err, sentinel) {
			t.Fatalf("drop read err = %v, want %v", err, sentinel)
		}

		gDelErr := deletions.NewGuardDeletions(deletions.Deps{
			Pending:   &failingPendingStore{},
			Approvals: &failingApprovals{approval: app, deleteErr: sentinel},
			Health:    &failingHealth{},
			Clock:     fixedClock{now: now},
		})
		if _, err := gDelErr.Execute(t.Context(), emptyInput); !errors.Is(err, sentinel) {
			t.Fatalf("drop delete err = %v, want %v", err, sentinel)
		}
	})
}

func TestGuardDeletions_ChecksThresholdLifetimeSingleCandidateAndRemovalIdentity(t *testing.T) {
	base := time.Date(2026, 11, 23, 10, 0, 0, 0, time.UTC)

	t.Run("30 of 99 tracked exceeds 30 percent threshold and pauses", func(t *testing.T) {
		g := deletions.NewGuardDeletions(deletions.Deps{
			Pending: &failingPendingStore{},
			Health:  &failingHealth{},
			Clock:   fixedClock{now: base},
		})
		v, err := g.Execute(t.Context(), transfer.GuardInput{
			Vault:      vaultID,
			Direction:  transfer.DirectionSend,
			Candidates: removals(30),
			Tracked:    99,
		})
		if err != nil || v != transfer.Pause {
			t.Fatalf("got (%v, %v), want (Pause, nil)", v, err)
		}
	})

	t.Run("single candidate still consumes keep approval", func(t *testing.T) {
		one := []transfer.Removal{{FileID: []byte{1}, Path: "a.md", BaseHash: "h1", RevID: []byte{9}}}
		app := &transfer.Approval{Direction: transfer.DirectionSend, Choice: transfer.ChoiceKeep, Files: one, GivenAt: base}
		g := deletions.NewGuardDeletions(deletions.Deps{
			Pending:   &failingPendingStore{},
			Approvals: &failingApprovals{approval: app},
			Health:    &failingHealth{},
			Clock:     fixedClock{now: base},
		})
		v, err := g.Execute(t.Context(), transfer.GuardInput{
			Vault:      vaultID,
			Direction:  transfer.DirectionSend,
			Candidates: one,
			Tracked:    10,
		})
		if err != nil || v != transfer.Keep {
			t.Fatalf("got (%v, %v), want (Keep, nil)", v, err)
		}
	})

	t.Run("approval valid at exact 24h boundary and expired 1s later", func(t *testing.T) {
		files := removals(6)
		appAtLimit := &transfer.Approval{Direction: transfer.DirectionSend, Choice: transfer.ChoiceKeep, Files: files, GivenAt: base}
		gAtLimit := deletions.NewGuardDeletions(deletions.Deps{
			Pending:   &failingPendingStore{},
			Approvals: &failingApprovals{approval: appAtLimit},
			Health:    &failingHealth{},
			Clock:     fixedClock{now: base.Add(24 * time.Hour)},
		})
		v, err := gAtLimit.Execute(t.Context(), transfer.GuardInput{
			Vault: vaultID, Direction: transfer.DirectionSend, Candidates: files, Tracked: 10,
		})
		if err != nil || v != transfer.Keep {
			t.Fatalf("at 24h boundary = (%v, %v), want (Keep, nil)", v, err)
		}

		appExpired := &transfer.Approval{Direction: transfer.DirectionSend, Choice: transfer.ChoiceKeep, Files: files, GivenAt: base}
		gExpired := deletions.NewGuardDeletions(deletions.Deps{
			Pending:   &failingPendingStore{},
			Approvals: &failingApprovals{approval: appExpired},
			Health:    &failingHealth{},
			Clock:     fixedClock{now: base.Add(24*time.Hour + time.Second)},
		})
		v, err = gExpired.Execute(t.Context(), transfer.GuardInput{
			Vault: vaultID, Direction: transfer.DirectionSend, Candidates: files, Tracked: 10,
		})
		if err != nil || v != transfer.Pause {
			t.Fatalf("past 24h boundary = (%v, %v), want (Pause, nil)", v, err)
		}
	})

	t.Run("candidate mismatch on FileID Path or RevID is not covered", func(t *testing.T) {
		shown := make([]transfer.Removal, 6)
		for i := range shown {
			shown[i] = transfer.Removal{
				FileID:   []byte{byte(i + 1)},
				Path:     "notes/f.md",
				BaseHash: "h",
				RevID:    []byte{byte(i + 10)},
			}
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
				app := &transfer.Approval{Direction: transfer.DirectionSend, Choice: transfer.ChoiceKeep, Files: shown, GivenAt: base}
				g := deletions.NewGuardDeletions(deletions.Deps{
					Pending:   &failingPendingStore{},
					Approvals: &failingApprovals{approval: app},
					Health:    &failingHealth{},
					Clock:     fixedClock{now: base},
				})
				v, err := g.Execute(t.Context(), transfer.GuardInput{
					Vault: vaultID, Direction: transfer.DirectionSend, Candidates: candidates, Tracked: 10,
				})
				if err != nil || v != transfer.Pause {
					t.Fatalf("%s: got (%v, %v), want (Pause, nil)", name, v, err)
				}
			})
		}
	})
}

func TestResolveDeletions_PropagatesStoreHealthAndApprovalErrors(t *testing.T) {
	now := time.Date(2026, 11, 23, 10, 0, 0, 0, time.UTC)
	pending := &transfer.PausedRemovals{Direction: transfer.DirectionSend, Files: removals(6), Tracked: 10, CreatedAt: now}
	sentinel := errors.New("storage failure")

	t.Run("read pending error", func(t *testing.T) {
		r := deletions.NewResolveDeletions(deletions.Deps{
			Pending: &failingPendingStore{readErr: sentinel},
			Health:  &failingHealth{},
			Clock:   fixedClock{now: now},
		})
		if _, err := r.Execute(t.Context(), vaultID, transfer.ChoiceRemove); !errors.Is(err, sentinel) {
			t.Fatalf("err = %v, want %v", err, sentinel)
		}
	})

	t.Run("delete pending error", func(t *testing.T) {
		r := deletions.NewResolveDeletions(deletions.Deps{
			Pending: &failingPendingStore{state: pending, deleteErr: sentinel},
			Health:  &failingHealth{},
			Clock:   fixedClock{now: now},
		})
		if _, err := r.Execute(t.Context(), vaultID, transfer.ChoiceRemove); !errors.Is(err, sentinel) {
			t.Fatalf("err = %v, want %v", err, sentinel)
		}
	})

	t.Run("clear health error", func(t *testing.T) {
		r := deletions.NewResolveDeletions(deletions.Deps{
			Pending: &failingPendingStore{state: pending},
			Health:  &failingHealth{clearErr: sentinel},
			Clock:   fixedClock{now: now},
		})
		if _, err := r.Execute(t.Context(), vaultID, transfer.ChoiceRemove); !errors.Is(err, sentinel) {
			t.Fatalf("err = %v, want %v", err, sentinel)
		}
	})

	t.Run("write approval error", func(t *testing.T) {
		r := deletions.NewResolveDeletions(deletions.Deps{
			Pending:   &failingPendingStore{state: pending},
			Approvals: &failingApprovals{writeErr: sentinel},
			Health:    &failingHealth{},
			Clock:     fixedClock{now: now},
		})
		if _, err := r.Execute(t.Context(), vaultID, transfer.ChoiceKeep); !errors.Is(err, sentinel) {
			t.Fatalf("err = %v, want %v", err, sentinel)
		}
	})
}
