package archive_test

import (
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/usecase/archive"
)

func TestDeletedChatRejectsAReplayAndANewQuestion(t *testing.T) {
	a, _, _ := createArchive()
	ctx := t.Context()
	start := createQuestion()
	begin(t, a, start)
	if err := a.Delete(ctx, chatID); err != nil {
		t.Fatal(err)
	}
	next := createContinuation()
	next.ParentID = ""
	for _, request := range []archive.Start{start, next} {
		got, err := a.BeginTurn(ctx, request)
		if !errors.Is(err, conversation.ErrMissing) || got != (archive.Receipt{}) {
			t.Fatalf("starting in deleted chat: %+v, %v", got, err)
		}
	}
}

func TestBeginTurnReturnsTheCurrentRevisionForRejectedRequests(t *testing.T) {
	a, store, _ := createArchive()
	ctx := t.Context()
	first := createQuestion()
	begin(t, a, first)
	finishQuestion(t, a, chatID)
	second := createContinuation()
	begin(t, a, second)
	want := archive.Receipt{ChatID: chatID, RunID: runID, AnswerID: answerID, Revision: 3}
	if got, err := a.BeginTurn(ctx, first); err != nil || got != want {
		t.Fatalf("replaying the first turn: %+v, %v, want %+v", got, err, want)
	}
	changed := first
	changed.Reference.QuestionID = otherID
	if got, err := a.BeginTurn(ctx, changed); !errors.Is(err, conversation.ErrConflict) || got != want {
		t.Fatalf("changed question identity: %+v, %v, want %+v and conflict", got, err, want)
	}
	failure := errors.New("read unavailable")
	store.SetError(finishedFile, failure)
	if got, err := a.BeginTurn(ctx, first); !errors.Is(err, failure) || got != want {
		t.Fatalf("unreadable first turn: %+v, %v, want %+v and %v", got, err, want, failure)
	}
	store.SetError(finishedFile, nil)
	page := getPage(t, a, archive.Selection{ChatID: chatID})
	if page.Revision != want.Revision || len(page.Messages) != 4 || page.Messages[3].IsInterrupted {
		t.Fatalf("messages after rejected requests: %+v", page)
	}
}

func TestBeginTurnKeepsQuestionsAfterThePreviousAnswer(t *testing.T) {
	for _, offset := range []time.Duration{-time.Hour, time.Minute} {
		a, _, clock := createArchive()
		begin(t, a, createQuestion())
		clock.Advance(time.Minute)
		finishQuestion(t, a, chatID)
		answered := clock.Now()
		clock.Set(answered.Add(offset))
		next := createContinuation()
		got, err := a.BeginTurn(t.Context(), next)
		want := archive.Receipt{IsStarted: true, Revision: 3, ChatID: chatID,
			RunID: next.Reference.RunID, AnswerID: next.Reference.AnswerID}
		if err != nil || got != want {
			t.Fatalf("starting with offset %v: %+v, %v, want %+v", offset, got, err, want)
		}
		page := getPage(t, a, archive.Selection{ChatID: chatID})
		at := clock.Now()
		if offset < 0 {
			at = answered.Add(time.Millisecond)
		}
		if len(page.Messages) != 4 || !page.Messages[2].At.Equal(at) || page.Messages[2].ParentID != answerID {
			t.Fatalf("continuation with offset %v: %+v, want question at %v", offset, page, at)
		}
	}
}
