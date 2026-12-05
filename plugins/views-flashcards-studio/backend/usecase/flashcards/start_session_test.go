package flashcards_test

import (
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	machineclock "github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/adapter/clock"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/adapter/reviewjson"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/ports"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/flashcards"
)

type unopenableStores struct{}

func (unopenableStores) Open(domain.Vault) (ports.LogStore, error) { return nil, errors.New("no log") }

func TestStartingASessionOpensTheRunItsAnswersGoTo(t *testing.T) {
	s := openVault(t, getVault())
	runs := flashcards.NewRunRegistry()
	log := &flashcards.Log{Stores: s.logs, Entropy: machineclock.Entropy{}, Format: reviewjson.Codec{}}
	start := flashcards.NewStartSession(s.session(getToday()), log, runs, newFakeClock(time.Unix(1700000000, 0)))

	started, err := start.Execute(t.Context(), s.vault, flashcards.Scope{})
	if err != nil {
		t.Fatalf("start: %v", err)
	}

	if started.Run == "" || len(started.Session.Queue) == 0 {
		t.Fatalf("started = %+v, want a run and cards", started)
	}
	if _, err := runs.GetRun(s.vault.ID, started.Run); err != nil {
		t.Errorf("the run %q is not open on the vault: %v", started.Run, err)
	}
}

func TestASessionThatCannotBeBuiltOpensNoRun(t *testing.T) {
	s := openVault(t, getVault())
	runs := flashcards.NewRunRegistry()
	log := &flashcards.Log{Stores: s.logs, Entropy: machineclock.Entropy{}, Format: reviewjson.Codec{}}
	start := flashcards.NewStartSession(s.session(getToday()), log, runs, newFakeClock(time.Unix(1700000000, 0)))

	_, err := start.Execute(t.Context(), s.vault, flashcards.Scope{IsNamed: true, Deck: "decks/Words.md"})

	if !errors.Is(err, flashcards.ErrBothNamed) {
		t.Fatalf("error = %v, want ErrBothNamed", err)
	}
	if _, err := runs.GetRun(s.vault.ID, ""); !errors.Is(err, flashcards.ErrNoRun) {
		t.Errorf("a run is open after a refused session: %v", err)
	}
}

func TestASessionWhoseRunCannotBeOpenedFails(t *testing.T) {
	s := openVault(t, getVault())
	log := &flashcards.Log{Stores: unopenableStores{}, Entropy: machineclock.Entropy{}, Format: reviewjson.Codec{}}
	start := flashcards.NewStartSession(s.session(getToday()), log, flashcards.NewRunRegistry(), newFakeClock(time.Unix(1700000000, 0)))

	started, err := start.Execute(t.Context(), s.vault, flashcards.Scope{})

	if err == nil || started.Run != "" {
		t.Fatalf("started = %+v, error = %v, want a failure and no run", started, err)
	}
}
