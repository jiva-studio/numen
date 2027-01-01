package archive_test

import (
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/usecase/archive"
)

func requireStartFailure(t *testing.T, a *archive.Archive, start archive.Start, want error) {
	t.Helper()
	receipt, err := a.BeginTurn(t.Context(), start)
	if !errors.Is(err, want) || receipt.IsStarted {
		t.Fatalf("start = %+v, %v, want no dispatch and %v", receipt, err, want)
	}
}

func TestInvalidQuestionsDoNotStartARun(t *testing.T) {
	a, store, _ := createArchive()
	for name, change := range map[string]func(*archive.Start){
		"chat":             func(s *archive.Start) { s.ChatID = "invalid" },
		"run":              func(s *archive.Start) { s.Reference.RunID = "invalid" },
		"question":         func(s *archive.Start) { s.Reference.QuestionID = "invalid" },
		"answer":           func(s *archive.Start) { s.Reference.AnswerID = "invalid" },
		"question as chat": func(s *archive.Start) { s.Reference.QuestionID = s.ChatID },
		"answer as chat":   func(s *archive.Start) { s.Reference.AnswerID = s.ChatID },
		"same message":     func(s *archive.Start) { s.Reference.AnswerID = s.Reference.QuestionID },
		"invalid text":     func(s *archive.Start) { s.Text = string([]byte{0xff}) },
		"blank text":       func(s *archive.Start) { s.Text = " \n\t" },
	} {
		t.Run(name, func(t *testing.T) {
			start := createQuestion()
			change(&start)
			requireStartFailure(t, a, start, conversation.ErrInvalid)
		})
	}
	if files, err := store.List(t.Context()); err != nil || len(files) != 0 {
		t.Fatalf("files after invalid questions = %+v, %v", files, err)
	}
}

func TestOnlyTheFirstRequestReceivesPermissionToDispatch(t *testing.T) {
	a, _, clock := createArchive()
	start := createQuestion()
	want := archive.Receipt{IsStarted: true, Revision: 1, ChatID: chatID, RunID: runID, AnswerID: answerID}
	if receipt, err := a.BeginTurn(t.Context(), start); err != nil || receipt != want {
		t.Fatalf("first receipt = %+v, %v, want %+v", receipt, err, want)
	}
	want.IsStarted = false
	if receipt, err := a.BeginTurn(t.Context(), start); err != nil || receipt != want {
		t.Fatalf("retry = %+v, %v, want %+v", receipt, err, want)
	}
	for _, change := range []func(*archive.Start){
		func(s *archive.Start) { s.Reference.AnswerID = otherID },
		func(s *archive.Start) { s.Text = "Revised question" },
		func(s *archive.Start) { s.ParentID = otherID },
	} {
		retry := start
		change(&retry)
		requireStartFailure(t, a, retry, conversation.ErrConflict)
	}
	page := getPage(t, a, archive.Selection{ChatID: chatID})
	if page.Revision != 1 || len(page.Messages) != 2 || !page.Messages[0].At.Equal(clock.Now()) {
		t.Fatalf("messages after retries = %+v", page)
	}
}

func TestAContinuationRequiresThePreviousAnswerAndNewMessageIDs(t *testing.T) {
	a, _, clock := createArchive()
	next := createContinuation()
	requireStartFailure(t, a, next, conversation.ErrMissing)
	begin(t, a, createQuestion())
	requireStartFailure(t, a, next, conversation.ErrConflict)
	finishQuestion(t, a, chatID)
	for _, change := range []func(*archive.Start){
		func(s *archive.Start) { s.ParentID = questionID },
		func(s *archive.Start) { s.Reference.QuestionID = answerID },
		func(s *archive.Start) { s.Reference.AnswerID = questionID },
	} {
		bad := next
		change(&bad)
		requireStartFailure(t, a, bad, conversation.ErrConflict)
	}
	begin(t, a, next)
	page := getPage(t, a, archive.Selection{ChatID: chatID})
	if page.Revision != 3 || len(page.Messages) != 4 || !page.Messages[2].At.Equal(clock.Now().Add(time.Millisecond)) {
		t.Fatalf("continuation = %+v", page)
	}
}

func TestInvalidOutputsPreserveThePendingQuestion(t *testing.T) {
	a, _, _ := createArchive()
	begin(t, a, createQuestion())
	for name, change := range map[string]func(*archive.Output){
		"chat":            func(o *archive.Output) { o.ChatID = "invalid" },
		"run":             func(o *archive.Output) { o.RunID = "invalid" },
		"sequence":        func(o *archive.Output) { o.Sequence = 0 },
		"invalid text":    func(o *archive.Output) { o.Text = string([]byte{0xff}) },
		"unknown status":  func(o *archive.Output) { o.Status = "unknown" },
		"success failure": func(o *archive.Output) { o.Failure = "offline" },
		"missing reason":  func(o *archive.Output) { o.Status = conversation.Failed },
		"interrupted text": func(o *archive.Output) {
			o.Status = conversation.Interrupted
		},
		"interrupted failure": func(o *archive.Output) {
			o.Status, o.Text, o.Failure = conversation.Interrupted, "", "offline"
		},
	} {
		t.Run(name, func(t *testing.T) {
			out := archive.Output{ChatID: chatID, RunID: runID, Status: conversation.Completed, Text: "Draft", Sequence: 1}
			change(&out)
			if err := a.FinishTurn(t.Context(), out); !errors.Is(err, conversation.ErrInvalid) {
				t.Fatalf("output = %v, want invalid", err)
			}
		})
	}
	page := getPage(t, a, archive.Selection{ChatID: chatID})
	if page.Revision != 1 || len(page.Messages) != 2 || page.Messages[1].Status != conversation.Pending || page.Messages[1].IsInterrupted {
		t.Fatalf("pending question = %+v", page)
	}
}

func TestTheFinalAnswerRecordsTheActualAgentModelAndTime(t *testing.T) {
	a, _, clock := createArchive()
	start := createQuestion()
	start.Agent, start.Model = "requested", "initial"
	begin(t, a, start)
	clock.Advance(time.Minute)
	out := archive.Output{ChatID: chatID, RunID: runID, Sequence: 1, Status: conversation.Stopped,
		Text: "Partial reply", Agent: "actual", Model: "selected"}
	if err := a.FinishTurn(t.Context(), out); err != nil {
		t.Fatal(err)
	}
	page := getPage(t, a, archive.Selection{ChatID: chatID})
	answer := page.Messages[1]
	if answer.Agent != out.Agent || answer.Model != out.Model || answer.Status != out.Status ||
		!answer.At.Equal(clock.Now()) || !page.Summary.LastModifiedAt.Equal(clock.Now()) || answer.Sequence != 1 {
		t.Fatalf("stored answer = %+v, summary = %+v", answer, page.Summary)
	}
}

func TestAnUnknownRunCannotInterruptTheCurrentQuestion(t *testing.T) {
	a, _, _ := createArchive()
	begin(t, a, createQuestion())
	out := archive.Output{ChatID: chatID, RunID: otherID, Sequence: 1, Status: conversation.Completed, Text: "Other reply"}
	if err := a.FinishTurn(t.Context(), out); !errors.Is(err, conversation.ErrConflict) {
		t.Fatalf("unknown run = %v", err)
	}
	page := getPage(t, a, archive.Selection{ChatID: chatID})
	if page.Revision != 1 || page.Messages[1].IsInterrupted || page.Messages[1].Status != conversation.Pending {
		t.Fatalf("current question = %+v", page)
	}
}
