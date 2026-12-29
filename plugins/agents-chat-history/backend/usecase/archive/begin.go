package archive

import (
	"context"
	"time"
	"unicode/utf8"

	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/ports"
)

// Start identifies the intended question and the answer to reserve.
type Start struct {
	ChatID    string
	Reference conversation.Reference
	ParentID  string
	Text      string
	Agent     string
	Model     string
}

// Receipt grants dispatch only to the caller that first committed the question.
type Receipt struct {
	IsStarted bool
	Revision  uint64
	ChatID    string
	RunID     string
	AnswerID  string
}

func (s Start) isValid() bool {
	ref := s.Reference
	return conversation.IsID(s.ChatID) && conversation.IsID(ref.RunID) && conversation.IsID(ref.QuestionID) &&
		conversation.IsID(ref.AnswerID) && ref.QuestionID != s.ChatID && ref.AnswerID != s.ChatID && ref.AnswerID != ref.QuestionID && utf8.ValidString(s.Text) &&
		conversation.GetTitle(s.Text) != ""
}

// BeginTurn commits a question before it can be sent to an agent.
func (a *Archive) BeginTurn(ctx context.Context, start Start) (Receipt, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !start.isValid() {
		return Receipt{}, conversation.ErrInvalid
	}
	catalog, err := a.readCatalog(ctx)
	if err != nil {
		return Receipt{}, err
	}
	if catalog.IsDeleted(start.ChatID) {
		return Receipt{}, conversation.ErrMissing
	}
	chat := catalog.Chats[start.ChatID]
	receipt := Receipt{IsStarted: false, ChatID: start.ChatID, RunID: start.Reference.RunID, AnswerID: start.Reference.AnswerID, Revision: catalog.Revision}
	if isRetry, err := a.checkStart(ctx, start, chat); err != nil || isRetry {
		return receipt, err
	}
	now := getTimeAfter(chat.Summary.LastMessageAt, a.clock.Now().UTC())
	turn := conversation.Turn{ChatID: start.ChatID, Reference: start.Reference, ParentID: start.ParentID, Question: start.Text,
		WrittenAt: now, ModifiedAt: now, Agent: start.Agent, Model: start.Model, Status: conversation.Pending,
		Answer: "", AnsweredAt: time.Time{}, Sequence: 0, FinishDigest: "", Failure: ""}
	if err := a.save(ctx, catalog, turn); err != nil {
		return Receipt{}, err
	}
	receipt.IsStarted = true
	a.active[start.ChatID] = activeRun{runID: start.Reference.RunID, isInterrupted: false}
	receipt.Revision++
	return receipt, nil
}

// getTimeAfter returns now, or the moment after the last message where the clock of the device that wrote it is ahead.
// Every device orders the turns of a chat by their time.
func getTimeAfter(last, now time.Time) time.Time {
	if now.After(last) {
		return now
	}
	return last.Add(time.Millisecond)
}

func (a *Archive) checkStart(ctx context.Context, start Start, chat conversation.Chat) (bool, error) {
	for _, ref := range chat.Turns {
		if ref.RunID == start.Reference.RunID {
			return true, start.checkRetry(ctx, a.records)
		}
		if ref.HasMessage(start.Reference.QuestionID) || ref.HasMessage(start.Reference.AnswerID) {
			return false, conversation.ErrConflict
		}
	}
	if len(chat.Turns) == 0 {
		if start.ParentID != "" {
			return false, conversation.ErrMissing
		}
		return false, nil
	}
	previous, err := a.records.ReadTurn(ctx, start.ChatID, chat.Turns[len(chat.Turns)-1].RunID)
	if err != nil {
		return false, err
	}
	if previous.Status == conversation.Pending || previous.Reference.AnswerID != start.ParentID {
		return false, conversation.ErrConflict
	}
	return false, nil
}

func (s Start) checkRetry(ctx context.Context, records ports.RecordReader) error {
	saved, err := records.ReadTurn(ctx, s.ChatID, s.Reference.RunID)
	if err != nil {
		return err
	}
	if saved.Reference != s.Reference || saved.Question != s.Text || saved.ParentID != s.ParentID {
		return conversation.ErrConflict
	}
	return nil
}
