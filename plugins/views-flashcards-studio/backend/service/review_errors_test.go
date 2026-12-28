package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/api"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/vaulttest"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/flashcards"
)

func TestReviewMethodsReturnNotFoundForAnUnknownVault(t *testing.T) {
	handler, _ := newAPI(t, getDeck())

	for name, call := range map[string]func(ctx context.Context) error{
		"StartSession": func(ctx context.Context) error {
			_, err := handler.StartSession(ctx, &api.StartSessionRequest{Vault: "nothing"})
			return err
		},
		"RecordReview": func(ctx context.Context) error {
			_, err := handler.RecordReview(ctx, &api.RecordReviewRequest{Vault: "nothing", Rating: api.RatingGood})
			return err
		},
		"UndoReview": func(ctx context.Context) error {
			_, err := handler.UndoReview(ctx, &api.UndoReviewRequest{Vault: "nothing", Answer: "nothing"})
			return err
		},
		"ListReviewDays": func(ctx context.Context) error {
			_, err := handler.ListReviewDays(ctx, &api.ListReviewDaysRequest{Vault: "nothing"})
			return err
		},
		"GetDeckNeighborhood": func(ctx context.Context) error {
			_, err := handler.GetDeckNeighborhood(ctx, &api.GetDeckNeighborhoodRequest{Vault: "nothing", Deck: "decks/Words.md"})
			return err
		},
		"GetVaultDeckPreset": func(ctx context.Context) error {
			_, err := handler.GetVaultDeckPreset(ctx, &api.GetVaultDeckPresetRequest{Vault: "nothing", Deck: "decks/Words.md"})
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			if err := call(t.Context()); codeOf(err) != server.CodeNotFound || !hasCause(err, host.ErrUnknownVault) {
				t.Errorf("the error is %v, want %s with %q", err, server.CodeNotFound, host.ErrUnknownVault)
			}
		})
	}
}

func TestReviewMethodsReturnTheCodeOfTheirError(t *testing.T) {
	notes := getPointedVault()
	notes["Lonely.md"] = vaulttest.NewPreset("Lonely", "---\ntype: preset\ngoal: retention\nnew_a_day: 2\n---\n\n# Lonely\n")
	handler, target := newAPI(t, notes)
	vault := string(target[0].ID)
	session := startSession(t, handler, target[0])
	answer := recordReview(t, handler, vault, session)

	record := func(run string, rating api.Rating) error {
		card := session.Cards[0]
		_, err := handler.RecordReview(t.Context(), &api.RecordReviewRequest{
			Vault: vault, Run: run, CardID: card.CardID, Template: card.Template, Rating: rating,
		})
		return err
	}
	undo := func(run, answer string) error {
		_, err := handler.UndoReview(t.Context(), &api.UndoReviewRequest{Vault: vault, Run: run, Answer: answer})
		return err
	}
	start := func(deck, preset string) error {
		_, err := handler.StartSession(t.Context(), &api.StartSessionRequest{Vault: vault, Deck: deck, Preset: new(preset)})
		return err
	}

	for _, one := range []struct {
		name    string
		err     error
		code    server.ErrorCode
		message string
	}{
		{"an answer without a rating", record(session.Run, api.RatingUnspecified), server.CodeInvalidArgument, flashcards.ErrNoRating.Error()},
		{"an answer on a run that is not open", record("nothing", api.RatingGood), server.CodeNotFound, flashcards.ErrNoRun.Error()},
		{"an undo without an answer", undo(session.Run, ""), server.CodeInvalidArgument, flashcards.ErrNoAnswer.Error()},
		{"an undo on a run that is not open", undo("nothing", answer), server.CodeNotFound, flashcards.ErrNoRun.Error()},
		{"a session over a deck and a preset", start("decks/Words.md", "Sanskrit.md"), server.CodeInvalidArgument, flashcards.ErrBothNamed.Error()},
		{"a session over a preset without decks", start("", "Lonely.md"), server.CodeFailedPrecondition, "error.noScheduledDeck"},
	} {
		if codeOf(one.err) != one.code || !strings.Contains(one.err.Error(), one.message) {
			t.Errorf("%s returned %v, want %s with %q", one.name, one.err, one.code, one.message)
		}
	}
}

func TestAStreamEndsWithTheErrorOfItsSend(t *testing.T) {
	handler, _ := newAPI(t, getDeck())
	errClosed := errors.New("the page is closed")

	if err := handler.WatchCardsDue(t.Context(), &api.WatchCardsDueRequest{}, func(res *api.WatchCardsDueResponse) error {
		if res.Counted != nil {
			return errClosed
		}
		return nil
	}); !errors.Is(err, errClosed) {
		t.Errorf("the stream of counts ended with %v, want the error of the send", err)
	}
	if err := handler.WatchReloads(t.Context(), &api.WatchReloadsRequest{}, func(*api.WatchReloadsResponse) error {
		return errClosed
	}); !errors.Is(err, errClosed) {
		t.Errorf("the stream of reloads ended with %v, want the error of the send", err)
	}
}
