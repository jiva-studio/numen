package flashcards_test

import (
	"context"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/review"
	machineclock "github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/adapter/clock"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/adapter/reviewjson"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/vaulttest"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/flashcards"
)

// copyRuns brings the run files of one device to the other, as Numen Sync does.
func copyRuns(t *testing.T, from, to vaulted) {
	t.Helper()
	for _, name := range getRunFiles(t, from) {
		content, err := from.env.Stub.Store.Read(t.Context(), name)
		if err != nil {
			t.Fatal(err)
		}
		to.env.Stub.Store.WriteFile(name, content)
	}
}

func TestTheReviewsOfTwoDevicesAreCountedTogether(t *testing.T) {
	t.Parallel()
	laptop, desktop := openVault(t, getVault()), openVault(t, getVault())
	on := review.CardID{Card: "k7m2xq9fzp", Template: "Recognize"}
	other := review.CardID{Card: "zpqrstvwxy", Template: "Recognize"}
	if _, err := laptop.run(t, vaulttest.GetEpoch()).Answer(t.Context(), on, review.Good, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := desktop.run(t, vaulttest.GetEpoch()).Answer(t.Context(), other, review.Again, 0); err != nil {
		t.Fatal(err)
	}

	copyRuns(t, laptop, desktop)
	copyRuns(t, desktop, laptop)

	for _, device := range []vaulted{laptop, desktop} {
		found, err := flashcards.Log{Stores: device.logs, Format: reviewjson.Codec{}}.Read(t.Context(), device.vault)
		if err != nil {
			t.Fatal(err)
		}
		var cards []review.CardID
		for _, answer := range found.Answers {
			cards = append(cards, answer.ReviewCard)
		}
		if len(cards) != 2 || !slices.Contains(cards, on) || !slices.Contains(cards, other) {
			t.Errorf("a device has the answers to %v, want both cards", cards)
		}
	}
}

func TestTheAnswersOfAnotherDeviceAreNew(t *testing.T) {
	t.Parallel()
	laptop, desktop := openVault(t, getVault()), openVault(t, getVault())
	on := review.CardID{Card: "k7m2xq9fzp", Template: "Recognize"}
	runs := flashcards.NewRunRegistry()
	changes := flashcards.NewLogChanges(desktop.logs, runs, func(context.Context) ([]domain.Vault, error) {
		return []domain.Vault{desktop.vault}, nil
	})
	if changes.HasNew(t.Context()) {
		t.Error("the first listing has new answers")
	}

	log := flashcards.Log{Stores: desktop.logs, Entropy: machineclock.Entropy{}, Format: reviewjson.Codec{}}
	clock := newFakeClock(vaulttest.GetEpoch())
	for range 2 {
		run, err := runs.Open(t.Context(), log, desktop.vault, clock)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := newTimedRun(run, clock).Answer(t.Context(), on, review.Good, 0); err != nil {
			t.Fatal(err)
		}
	}
	if changes.HasNew(t.Context()) {
		t.Error("the answers given here are new")
	}

	arriving := laptop.run(t, vaulttest.GetEpoch())
	for range 2 {
		if _, err := arriving.Answer(t.Context(), on, review.Good, 0); err != nil {
			t.Fatal(err)
		}
		copyRuns(t, laptop, desktop)
		if !changes.HasNew(t.Context()) {
			t.Error("the answers of the other device are not new")
		}
		if changes.HasNew(t.Context()) {
			t.Error("the answers of the other device are new twice")
		}
	}
}
