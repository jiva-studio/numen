package service

import (
	"testing"

	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/api"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/vaulttest"
)

func TestListReviewDays_ReturnsTheAnsweredAndTheComingDays(t *testing.T) {
	handler, target := newAPI(t, getDeck())
	vault := string(target[0].ID)
	session := startSession(t, handler, target[0])
	card := session.Cards[0]
	if _, err := handler.RecordReview(t.Context(), &api.RecordReviewRequest{
		Vault: vault, Run: session.Run, CardID: card.CardID, Template: card.Template, Rating: api.RatingEasy,
	}); err != nil {
		t.Fatal(err)
	}
	today := getReviewDay().GetName(vaulttest.GetEpoch())

	list := func(from, to string) *api.ListReviewDaysResponse {
		out, err := handler.ListReviewDays(t.Context(), &api.ListReviewDaysRequest{Vault: vault, From: from, To: to})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}

	all := list("", "")
	if all.Streak != 1 || all.Reviewed != 1 || len(all.Days) != 1 || len(all.Due) != 1 {
		t.Fatalf("the vault has %+v, want one answered day and one coming day", all)
	}
	if got, want := *all.Days[0], (api.ReviewDay{Day: today, Reviewed: 1, Easy: 1}); got != want {
		t.Errorf("the answered day is %+v, want %+v", got, want)
	}
	if got := all.Due[0]; got.Day <= today || got.Reviewed != 1 {
		t.Errorf("the coming day is %+v, want one card after %s", got, today)
	}

	if got := list(today, today); len(got.Days) != 1 || len(got.Due) != 0 {
		t.Errorf("the range of today has %+v, want the answered day alone", got)
	}
	if got := list(all.Due[0].Day, "9999-12-31"); len(got.Days) != 0 || len(got.Due) != 1 || got.Reviewed != 1 {
		t.Errorf("the range after today has %+v, want the coming day alone and the count of the whole vault", got)
	}
}
