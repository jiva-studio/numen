package archive_test

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/usecase/archive"
)

func TestMessagePagesRespectTheAnchorAndTheLimit(t *testing.T) {
	a, _, _ := createArchive()
	begin(t, a, createQuestion())
	finishQuestion(t, a, chatID)
	next := createContinuation()
	begin(t, a, next)
	q, reply := next.Reference.QuestionID, next.Reference.AnswerID
	for _, test := range []struct {
		name           string
		selection      archive.Selection
		ids            []string
		earlier, later bool
	}{
		{"latest", archive.Selection{Limit: 2}, []string{q, reply}, true, false},
		{"before first", archive.Selection{BeforeID: questionID}, nil, false, true},
		{"before second question", archive.Selection{BeforeID: q, Limit: 1}, []string{answerID}, true, true},
		{"before last", archive.Selection{BeforeID: reply, Limit: 2}, []string{answerID, q}, true, true},
		{"after first", archive.Selection{AfterID: questionID, Limit: 2}, []string{answerID, q}, true, true},
		{"after first answer", archive.Selection{AfterID: answerID, Limit: 1}, []string{q}, true, true},
		{"after second question", archive.Selection{AfterID: q}, []string{reply}, true, false},
		{"after last", archive.Selection{AfterID: reply}, nil, true, false},
		{"at first", archive.Selection{MessageID: questionID, Limit: 2}, []string{questionID, answerID}, false, true},
		{"at second question", archive.Selection{MessageID: q, Limit: 2}, []string{answerID, q}, true, true},
		{"at last", archive.Selection{MessageID: reply, Limit: 3}, []string{answerID, q, reply}, true, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			selection := test.selection
			selection.ChatID = chatID
			page := getPage(t, a, selection)
			var got []string
			for _, message := range page.Messages {
				got = append(got, message.ID)
			}
			if !slices.Equal(got, test.ids) || page.HasEarlier != test.earlier || page.HasLater != test.later {
				t.Fatalf("page = %+v, want %v, earlier %t, later %t", page, test.ids, test.earlier, test.later)
			}
		})
	}
}

func TestMessageReadsRejectInvalidOrMissingAnchors(t *testing.T) {
	a, _, _ := createArchive()
	begin(t, a, createQuestion())
	for _, selection := range []archive.Selection{
		{ChatID: "invalid"},
		{ChatID: chatID, Limit: -1},
		{ChatID: chatID, Limit: 101},
		{ChatID: chatID, MessageID: questionID, AfterID: answerID},
		{ChatID: chatID, BeforeID: questionID, AfterID: answerID},
		{ChatID: chatID, MessageID: "invalid"},
	} {
		if _, err := a.GetMessages(t.Context(), selection); !errors.Is(err, conversation.ErrInvalid) {
			t.Errorf("selection %+v: %v, want invalid", selection, err)
		}
	}
	for _, selection := range []archive.Selection{{ChatID: otherID}, {ChatID: chatID, MessageID: otherID}} {
		if _, err := a.GetMessages(t.Context(), selection); !errors.Is(err, conversation.ErrMissing) {
			t.Errorf("selection %+v: %v, want missing", selection, err)
		}
	}
}

func TestTheDefaultPageHoldsTheLatestTwentyMessages(t *testing.T) {
	a, _, _ := createArchive()
	var parent string
	for n := range 11 {
		ref := conversation.Reference{
			RunID:      fmt.Sprintf("00000000-0000-4000-8000-%012d", 3*n+10),
			QuestionID: fmt.Sprintf("00000000-0000-4000-8000-%012d", 3*n+11),
			AnswerID:   fmt.Sprintf("00000000-0000-4000-8000-%012d", 3*n+12),
		}
		begin(t, a, archive.Start{ChatID: chatID, Reference: ref, ParentID: parent, Text: "Next paragraph"})
		out := archive.Output{ChatID: chatID, RunID: ref.RunID, Sequence: 1, Text: "Draft", Status: conversation.Completed}
		if err := a.FinishTurn(t.Context(), out); err != nil {
			t.Fatal(err)
		}
		parent = ref.AnswerID
	}
	page := getPage(t, a, archive.Selection{ChatID: chatID})
	if len(page.Messages) != 20 || !page.HasEarlier || page.HasLater || page.Messages[19].ID != parent {
		t.Fatalf("default page = %+v", page)
	}
	all := getPage(t, a, archive.Selection{ChatID: chatID, Limit: 100})
	if len(all.Messages) != 22 || all.HasEarlier || all.HasLater {
		t.Fatalf("full page = %+v", all)
	}
}

func TestMessageReadsOpenOnlyTheTurnsOnThePage(t *testing.T) {
	a, store, _ := createArchive()
	begin(t, a, createQuestion())
	finishQuestion(t, a, chatID)
	next := createContinuation()
	begin(t, a, next)
	failure := errors.New("first turn is unreadable")
	store.SetError(finishedFile, failure)
	page := getPage(t, a, archive.Selection{ChatID: chatID, AfterID: answerID})
	if len(page.Messages) != 2 || page.Messages[0].ID != next.Reference.QuestionID {
		t.Fatalf("second turn = %+v", page)
	}
	if _, err := a.GetMessages(t.Context(), archive.Selection{ChatID: chatID}); !errors.Is(err, failure) {
		t.Fatalf("both turns = %v, want the first turn's error", err)
	}
}

func TestMessageReadsRejectAFileWithAnotherQuestionID(t *testing.T) {
	a, store, _ := createArchive()
	begin(t, a, createQuestion())
	raw, err := store.Read(t.Context(), pendingFile)
	if err != nil {
		t.Fatal(err)
	}
	changed := bytes.Replace(raw, []byte(questionID), []byte(otherID), 1)
	if err := store.Write(t.Context(), pendingFile, changed); err != nil {
		t.Fatal(err)
	}
	if _, err := a.GetMessages(t.Context(), archive.Selection{ChatID: chatID}); !errors.Is(err, conversation.ErrCorrupt) {
		t.Fatalf("mismatched reference = %v, want corrupt", err)
	}
}

func TestTurnRequestsReturnReadFailures(t *testing.T) {
	a, store, _ := createArchive()
	start := createQuestion()
	begin(t, a, start)
	out := archive.Output{ChatID: chatID, RunID: runID, Sequence: 1, Text: "Answer", Status: conversation.Completed}
	failure := errors.New("read failed")
	for _, file := range []string{"catalog.json", pendingFile} {
		store.SetError(file, failure)
		requireStartFailure(t, a, start, failure)
		requireStartFailure(t, a, createContinuation(), failure)
		if _, err := a.GetMessages(t.Context(), archive.Selection{ChatID: chatID}); !errors.Is(err, failure) {
			t.Fatalf("reading %s: %v", file, err)
		}
		if err := a.FinishTurn(t.Context(), out); !errors.Is(err, failure) {
			t.Fatalf("finishing with unreadable %s: %v", file, err)
		}
		store.SetError(file, nil)
	}
	if err := a.FinishTurn(t.Context(), out); err != nil {
		t.Fatal(err)
	}
	page := getPage(t, a, archive.Selection{ChatID: chatID})
	if page.Revision != 2 || page.Messages[1].Text != out.Text || page.Messages[1].IsInterrupted {
		t.Fatalf("retried answer = %+v", page)
	}
}
