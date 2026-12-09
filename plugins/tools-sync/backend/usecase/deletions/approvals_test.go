package deletions_test

import (
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/healthkeytest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/deletions"
)

func (s *setup) resolve(t *testing.T, choice transfer.Choice) {
	t.Helper()
	if _, err := s.answer.Execute(t.Context(), vaultID, s.store.states[vaultID].ID, choice); err != nil {
		t.Fatal(err)
	}
}

func TestGuardDeletions_KeepsTheAnswerUntilAPassHasNoRemovalsLeft(t *testing.T) {
	t.Parallel()
	s := newSetup()
	s.check(t, transfer.DirectionSend, 6, 10)
	s.resolve(t, transfer.ChoiceRemove)

	first := s.check(t, transfer.DirectionSend, 6, 10)
	second := s.check(t, transfer.DirectionSend, 6, 10)
	done := s.check(t, transfer.DirectionSend, 0, 10)
	later := s.check(t, transfer.DirectionSend, 6, 10)

	if first != transfer.Go || second != transfer.Go {
		t.Errorf("verdicts after the answer = %d, %d, want Go for each pass until the removals are done", first, second)
	}
	if done != transfer.Go {
		t.Errorf("verdict with no removals = %d, want Go", done)
	}
	if later != transfer.Pause {
		t.Errorf("verdict of the same removals after they were done = %d, want Pause: the answer is gone", later)
	}
}

func TestGuardDeletions_KeepsTheFilesForEachPassAfterThePersonAnsweredKeep(t *testing.T) {
	t.Parallel()
	s := newSetup()
	s.check(t, transfer.DirectionApply, 6, 10)
	s.resolve(t, transfer.ChoiceKeep)

	first := s.check(t, transfer.DirectionApply, 6, 10)
	again := s.check(t, transfer.DirectionApply, 6, 10)

	if first != transfer.Keep || again != transfer.Keep {
		t.Errorf("verdicts after the answer = %d, %d, want Keep until the pass that keeps them is done", first, again)
	}
}

func TestGuardDeletions_KeepsTheFilesWhenOneOfThemWasEditedAfterTheAnswer(t *testing.T) {
	t.Parallel()
	s := newSetup()
	s.check(t, transfer.DirectionApply, 5, 10)
	s.resolve(t, transfer.ChoiceKeep)

	verdict := s.check(t, transfer.DirectionApply, 4, 10)

	if verdict != transfer.Keep {
		t.Errorf("verdict for 4 of the 5 files the person kept = %d, want Keep: fewer files than the threshold do not remove them", verdict)
	}
}

func TestResolveDeletions_KeepsThePauseWhenTheWriteOfTheAnswerFails(t *testing.T) {
	t.Parallel()
	s := newSetup()
	s.check(t, transfer.DirectionApply, 5, 10)
	pauseID := s.store.states[vaultID].ID
	broken := deletions.NewResolveDeletions(deletions.Deps{
		Pending: &failingPendingStore{state: new(s.store.states[vaultID]), writeErr: errors.New("disk full")}, Health: s.health, Clock: fixedClock{now: s.now},
	})

	if _, err := broken.Execute(t.Context(), vaultID, pauseID, transfer.ChoiceKeep); err == nil {
		t.Fatal("a failed write of the answer gave no error")
	}
	verdict := s.check(t, transfer.DirectionApply, 4, 10)

	if verdict != transfer.Pause {
		t.Errorf("verdict after the answer was not written = %d, want Pause: the person is asked again", verdict)
	}
}

func TestResolveDeletions_RefusesAnAnswerForAPauseThatNoLongerWaits(t *testing.T) {
	t.Parallel()
	s := newSetup()
	s.check(t, transfer.DirectionSend, 6, 10)
	shown := s.store.states[vaultID].ID
	s.resolve(t, transfer.ChoiceKeep)
	s.check(t, transfer.DirectionSend, 0, 10)
	s.check(t, transfer.DirectionApply, 8, 10)

	_, err := s.answer.Execute(t.Context(), vaultID, shown, transfer.ChoiceRemove)

	if !errors.Is(err, deletions.ErrPauseChanged) {
		t.Errorf("error = %v, want ErrPauseChanged for an answer meant for the earlier pause", err)
	}
	if paused := s.store.states[vaultID]; paused.Answer != nil || paused.ID == shown {
		t.Errorf("pending = %+v, want the new pause unanswered", paused)
	}
}

func TestResolveDeletions_RefusesASecondAnswerToTheSamePause(t *testing.T) {
	t.Parallel()
	s := newSetup()
	s.check(t, transfer.DirectionSend, 6, 10)
	pauseID := s.store.states[vaultID].ID
	s.resolve(t, transfer.ChoiceKeep)

	_, err := s.answer.Execute(t.Context(), vaultID, pauseID, transfer.ChoiceRemove)

	if !errors.Is(err, deletions.ErrPauseChanged) {
		t.Errorf("error = %v, want ErrPauseChanged", err)
	}
	if answer := s.store.states[vaultID].Answer; answer == nil || answer.Choice != transfer.ChoiceKeep {
		t.Errorf("answer = %+v, want the first answer kept", answer)
	}
}

func TestGuardDeletions_UsesTheAnswerOnlyForTheDirectionItWasGivenFor(t *testing.T) {
	t.Parallel()
	s := newSetup()
	s.check(t, transfer.DirectionApply, 6, 10)
	s.resolve(t, transfer.ChoiceRemove)

	send := s.check(t, transfer.DirectionSend, 6, 10)
	quiet := s.check(t, transfer.DirectionSend, 0, 10)
	apply := s.check(t, transfer.DirectionApply, 6, 10)

	if send != transfer.Pause {
		t.Errorf("verdict of a send after the answer to an apply = %d, want Pause: the answer is not for a send", send)
	}
	if quiet != transfer.Go || apply != transfer.Go {
		t.Errorf("verdicts = %d, %d, want Go: a send does not replace or drop the answer to an apply", quiet, apply)
	}
}

func TestGuardDeletions_AsksAgainForMoreFilesThanThePersonWasShown(t *testing.T) {
	t.Parallel()
	s := newSetup()
	s.check(t, transfer.DirectionSend, 7, 20)
	s.resolve(t, transfer.ChoiceRemove)

	verdict := s.check(t, transfer.DirectionSend, 12, 20)

	if verdict != transfer.Pause {
		t.Errorf("verdict for 12 files after the answer for 7 = %d, want Pause", verdict)
	}
	if paused := s.store.states[vaultID]; len(paused.Files) != 12 || paused.Answer != nil {
		t.Errorf("pending = %d files, answer %+v, want the 12 the person now has to answer for", len(paused.Files), paused.Answer)
	}
}

func TestGuardDeletions_DoesNotUseAnAnswerForOtherFilesOfTheSameNumber(t *testing.T) {
	t.Parallel()
	s := newSetup()
	s.check(t, transfer.DirectionSend, 6, 10)
	s.resolve(t, transfer.ChoiceRemove)
	others := removals(6)
	for i := range others {
		others[i].BaseHash += "-edited"
	}

	verdict, err := s.guard.Execute(t.Context(), transfer.GuardInput{Vault: vaultID, Direction: transfer.DirectionSend, Candidates: others, Tracked: 10})

	if err != nil || verdict != transfer.Pause {
		t.Errorf("verdict = %d, error = %v, want Pause: the files changed after they were shown", verdict, err)
	}
}

func TestGuardDeletions_UsesTheAnswerForFewerOfTheFilesThePersonWasShown(t *testing.T) {
	t.Parallel()
	s := newSetup()
	s.check(t, transfer.DirectionSend, 6, 10)
	s.resolve(t, transfer.ChoiceRemove)

	verdict := s.check(t, transfer.DirectionSend, 5, 10)

	if verdict != transfer.Go {
		t.Errorf("verdict for 5 of the 6 files shown = %d, want Go", verdict)
	}
}

func TestGuardDeletions_AsksAgainAfterTheLifetimeOfTheAnswer(t *testing.T) {
	t.Parallel()
	s := newSetup()
	s.check(t, transfer.DirectionSend, 6, 10)
	s.resolve(t, transfer.ChoiceKeep)
	later := deletions.NewGuardDeletions(deletions.Deps{Pending: s.store, Health: s.health, Clock: fixedClock{now: s.now.Add(deletions.ApprovalLifetime + time.Second)}})

	verdict, err := later.Execute(t.Context(), transfer.GuardInput{Vault: vaultID, Direction: transfer.DirectionSend, Candidates: removals(4), Tracked: 10})

	if err != nil || verdict != transfer.Pause {
		t.Errorf("verdict = %d, error = %v, want Pause for an answer older than its lifetime", verdict, err)
	}
}

func TestGuardDeletions_DropsTheAnswerWhenThePassRemovesOnlyOtherFiles(t *testing.T) {
	t.Parallel()
	s := newSetup()
	s.check(t, transfer.DirectionSend, 6, 10)
	s.resolve(t, transfer.ChoiceRemove)
	other := []transfer.Removal{{FileID: []byte{99}, Path: "Other.md", BaseHash: "other", RevID: nil}}

	verdict, err := s.guard.Execute(t.Context(), transfer.GuardInput{Vault: vaultID, Direction: transfer.DirectionSend, Candidates: other, Tracked: 10})

	if err != nil || verdict != transfer.Go {
		t.Errorf("verdict = %d, error = %v, want Go for one file under the threshold", verdict, err)
	}
	if _, isKept := s.store.states[vaultID]; isKept {
		t.Error("the answer is still kept after a pass that removes none of its files")
	}
}

func TestResolveDeletions_ClearsOnlyTheHealthItemOfItsVault(t *testing.T) {
	t.Parallel()
	s := newSetup()
	s.check(t, transfer.DirectionSend, 6, 10)
	if _, err := s.guard.Execute(t.Context(), transfer.GuardInput{Vault: "vault-2", Direction: transfer.DirectionSend, Candidates: removals(6), Tracked: 10}); err != nil {
		t.Fatal(err)
	}

	s.resolve(t, transfer.ChoiceKeep)

	if _, isShown := s.health.items[deletions.GetHealthKey("vault-2")]; !isShown {
		t.Error("answering one vault cleared the health item of another vault that is still paused")
	}
	if _, isShown := s.health.items[deletions.GetHealthKey(vaultID)]; isShown {
		t.Error("the health item of the answered vault is still shown")
	}
	if key := deletions.GetHealthKey("01M7WEFFR86SKR8EG3SV5HF4XS"); !healthkeytest.IsValid(key) {
		t.Errorf("the key %q is not valid for the host", key)
	}
}
