package service

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/api"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/review"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/adapter/reviewjson"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/vaulttest"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/ports"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/flashcards"
)

func recordReview(t *testing.T, handler *API, vault string, session *api.StartSessionResponse) string {
	t.Helper()
	if len(session.Cards) == 0 {
		t.Fatal("the vault has no cards due")
	}
	card := session.Cards[0]
	out, err := handler.RecordReview(t.Context(), &api.RecordReviewRequest{
		Vault: vault, Run: session.Run,
		CardID: card.CardID, Template: card.Template,
		Rating: api.RatingGood,
	})
	if err != nil {
		t.Fatal(err)
	}
	return out.Answer
}

// A card that has been answered before is returned with its current schedule
// state: it has been seen, and it has a due instant the page can parse. A card
// never answered carries neither.
func TestStartSession_ReviewedCardHasScheduleState(t *testing.T) {
	handler, target := newAPI(t, getDeck())
	v := target[0]

	first := startSession(t, handler, v)
	for _, card := range first.Cards {
		if !card.IsNew {
			t.Errorf("a card nobody answered says it is not new: %+v", card)
		}
		if card.Due != "" {
			t.Errorf("a card nobody answered is due at %q", card.Due)
		}
	}
	recordReview(t, handler, string(v.ID), first)

	// Answered well, so the card is due in minutes and is presented again in this
	// session: the card carries the state from that answer.
	next := startSession(t, handler, v)
	if len(next.Cards) == 0 {
		t.Fatal("the card answered a moment ago is not asked again")
	}
	card := next.Cards[0]
	if card.IsNew {
		t.Error("a card already answered says it was not seen")
	}
	if _, err := time.Parse(review.TimestampLayout, card.Due); err != nil {
		t.Errorf("the card is due at %q, which the page cannot read: %v", card.Due, err)
	}
}

// unreadable is a host whose list of vaults cannot be read.
type unreadable struct{ *hosttest.Vault }

func (u unreadable) With(id domain.VaultID) unreadable { return unreadable{Vault: u.Vault.With(id)} }

func (unreadable) GetVaults(context.Context) ([]domain.Vault, error) {
	return nil, errors.New("the list of vaults cannot be read")
}

// A window that cannot read the installation's vaults reports the error. An empty
// list would read as an installation holding no vaults, which informs the user
// their vaults are gone.
func TestAWindowThatCannotReadTheVaultsReturnsSo(t *testing.T) {
	_, _, installation := newAPIOn(t)
	handler := New(Config{GetVault: unreadable{Vault: installation.Host}.vaults(), Store: vaulttest.NewFolders(installation.Host), Now: vaulttest.NewClock()}).newReviewHandler()

	stream, err := newFlashcardsClient(t, handler).WatchCardsDue(t.Context(),
		&api.WatchCardsDueRequest{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(stream.Close)
	if stream.Receive() {
		t.Fatalf("a window that cannot read the vaults listed %+v", stream.Msg())
	}
	if codeOf(stream.Err()) != server.CodeInternal {
		t.Errorf("failed with %v", codeOf(stream.Err()))
	}
}

// A deck edited in place keeps its size and its stamp, and the window keeps no
// review card of it past a report that something moved.
func TestAReportedChangeForgetsTheCardsAlreadyParsed(t *testing.T) {
	handler, target, installation := newAPIOn(t, getDeck())
	v := target[0]
	reviewCards := handler.getFlashReview().Reviews.ReviewCards

	before, err := reviewCards.Execute(t.Context(), v)
	if err != nil || len(before) != 1 {
		t.Fatalf("the vault stands as %d review cards and %v", len(before), err)
	}

	pos := filepath.Join(v.Path, "decks", "Words.md")
	info, err := os.Stat(pos)
	if err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(getDeck()["decks/Words.md"], "### Word\n\nLeaf mold", "### Word\n\nMold leaf", 1)
	if err := os.WriteFile(pos, []byte(edited), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(pos, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}

	stale, err := reviewCards.Execute(t.Context(), v)
	if err != nil || !isFront(stale[0], "Leaf mold") {
		t.Fatalf("the review cards were parsed again without a report: %+v %v", stale, err)
	}

	stream, err := newFlashcardsClient(t, handler).WatchReloads(t.Context(), &api.WatchReloadsRequest{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(stream.Close)
	if !stream.Receive() {
		t.Fatalf("the stream said nothing: %v", stream.Err())
	}
	installation.Host.Move()
	if !stream.Receive() || !stream.Msg().Reload {
		t.Fatalf("did not receive refresh signal: %v", stream.Err())
	}
	fresh, err := reviewCards.Execute(t.Context(), v)
	if err != nil || !isFront(fresh[0], "Mold leaf") {
		t.Errorf("the review cards stand as they were after a report: %+v %v", fresh, err)
	}
}

func isFront(f flashcards.ReviewCard, word string) bool {
	front, _ := f.Lay()
	return strings.Contains(front, word)
}

var errNothingRead = errors.New("the store cannot be read")

// unopenable is stores that open no vault.
type unopenable struct{}

func (unopenable) Open(domain.Vault) (ports.LogStore, error) {
	return nil, errNothingRead
}

// A vault whose answers cannot be counted is an internal error and no list of
// days.
func TestAVaultWhoseAnswersCannotBeCountedIsRefused(t *testing.T) {
	handler, target := newAPI(t, getDeck())
	handler.getFlashReview().Counts.GetReviewDays = flashcards.NewGetReviewDays(
		flashcards.NewCountReviews(unopenable{}, reviewjson.Codec{}, handler.getFlashReview().Schedules.Schedules, getReviewDay(), vaulttest.NewClock()))

	out, err := handler.ListReviewDays(t.Context(),
		&api.ListReviewDaysRequest{Vault: string(target[0].ID)})
	if codeOf(err) != server.CodeInternal {
		t.Errorf("failed with %v", codeOf(err))
	}
	if out != nil {
		t.Errorf("days came back with %+v", out)
	}
}

// appendRefusing is a store whose file takes no answer.
type appendRefusing struct{ ports.LogStore }

func (appendRefusing) AppendLog(context.Context, string, []byte) error {
	return errNothingRead
}

type refusingStores struct{}

func (refusingStores) Open(domain.Vault) (ports.LogStore, error) { return appendRefusing{}, nil }

// An answer the run's file would not take is an internal error, and so is the
// taking back of one.
func TestAnAnswerTheRunCannotWriteIsRefused(t *testing.T) {
	handler, target := newAPI(t, getDeck())
	handler.getFlashReview().Reviews.Log.Stores = refusingStores{}
	v := target[0]
	session := startSession(t, handler, v)
	card := session.Cards[0]

	out, err := handler.RecordReview(t.Context(), &api.RecordReviewRequest{
		Vault: string(v.ID), Run: session.Run,
		CardID: card.CardID, Template: card.Template, Rating: api.RatingGood,
	})
	if codeOf(err) != server.CodeInternal || out != nil {
		t.Errorf("answering came back with %+v and %v, want an internal error", out, err)
	}

	back, err := handler.UndoReview(t.Context(), &api.UndoReviewRequest{
		Vault: string(v.ID), Run: session.Run, Answer: "01J8F3K2M9QRSTVWXYZ012",
	})
	if codeOf(err) != server.CodeInternal || back != nil {
		t.Errorf("taking back came back with %+v and %v, want an internal error", back, err)
	}
}

// A session that cannot be worked out is an internal error and opens no run.
func TestASessionThatCannotBeWorkedOutIsRefused(t *testing.T) {
	handler, target := newAPI(t, getDeck())
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	out, err := handler.StartSession(ctx, &api.StartSessionRequest{Vault: string(target[0].ID)})
	if codeOf(err) != server.CodeInternal || out != nil {
		t.Errorf("a session that could not be worked out came back with %+v and %v", out, err)
	}
}

func (u unreadable) vaults() func(domain.VaultID) ports.HostVault {
	return func(id domain.VaultID) ports.HostVault {
		on := u.With(id)
		return ports.HostVault{Files: on, Writer: on, Index: on, Notes: on, Links: on, Cache: on, Selector: on}
	}
}
