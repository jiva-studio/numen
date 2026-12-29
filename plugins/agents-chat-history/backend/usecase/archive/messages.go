package archive

import (
	"context"

	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
)

// Selection anchors a page at, before or after a visible message.
type Selection struct {
	ChatID    string
	MessageID string
	BeforeID  string
	AfterID   string
	Limit     int
}

// Page is a sequence of consecutive messages, oldest first.
type Page struct {
	Summary    conversation.Summary
	Messages   []conversation.Message
	HasEarlier bool
	HasLater   bool
	Revision   uint64
}

func getPosition(turns []conversation.Reference, id string) (int, error) {
	if !conversation.IsID(id) {
		return 0, conversation.ErrInvalid
	}
	for n, ref := range turns {
		if ref.QuestionID == id {
			return 2 * n, nil
		}
		if ref.AnswerID == id {
			return 2*n + 1, nil
		}
	}
	return 0, conversation.ErrMissing
}

func (s Selection) getBounds(turns []conversation.Reference) (int, int, error) {
	limit, err := getLimit(s.Limit)
	if err != nil {
		return 0, 0, err
	}
	count := 2 * len(turns)
	var anchor string
	for _, id := range []string{s.MessageID, s.BeforeID, s.AfterID} {
		if id == "" {
			continue
		}
		if anchor != "" {
			return 0, 0, conversation.ErrInvalid
		}
		anchor = id
	}
	if anchor == "" {
		return max(0, count-limit), count, nil
	}
	pos, err := getPosition(turns, anchor)
	if err != nil {
		return 0, 0, err
	}
	switch {
	case s.BeforeID != "":
		return max(0, pos-limit), pos, nil
	case s.AfterID != "":
		return pos + 1, min(count, pos+1+limit), nil
	default:
		start := max(0, min(pos-limit/2, count-limit))
		return start, min(count, start+limit), nil
	}
}

// GetMessages loads only the turns intersecting the requested page.
func (a *Archive) GetMessages(ctx context.Context, selection Selection) (Page, error) {
	if !conversation.IsID(selection.ChatID) {
		return Page{}, conversation.ErrInvalid
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	catalog, err := a.readCatalog(ctx)
	if err != nil {
		return Page{}, err
	}
	chat, ok := catalog.Chats[selection.ChatID]
	if !ok {
		return Page{}, conversation.ErrMissing
	}
	start, end, err := selection.getBounds(chat.Turns)
	if err != nil {
		return Page{}, err
	}
	page := Page{Summary: chat.Summary, Revision: catalog.Revision, HasEarlier: start > 0, HasLater: end < len(chat.Turns)*2,
		Messages: make([]conversation.Message, 0, end-start)}
	for pos := start / 2; pos*2 < end && start < end; pos++ {
		turn, err := a.records.ReadTurn(ctx, selection.ChatID, chat.Turns[pos].RunID)
		if err != nil {
			return Page{}, err
		}
		if turn.Reference != chat.Turns[pos] {
			return Page{}, conversation.ErrCorrupt
		}
		if pos*2 >= start {
			page.Messages = append(page.Messages, getQuestion(turn))
		}
		if pos*2+1 < end {
			answer := getAnswer(turn)
			answer.IsInterrupted = a.active[selection.ChatID].hasInterruptedAnswer(turn)
			page.Messages = append(page.Messages, answer)
		}
	}
	return page, nil
}

func (r activeRun) hasInterruptedAnswer(turn conversation.Turn) bool {
	return turn.Status == conversation.Pending && (r.runID != turn.Reference.RunID || r.isInterrupted)
}

func getQuestion(turn conversation.Turn) conversation.Message {
	return conversation.Message{ID: turn.Reference.QuestionID, RunID: turn.Reference.RunID, ParentID: turn.ParentID,
		Role: "user", Text: turn.Question, At: turn.WrittenAt, Status: conversation.Completed, Sequence: 0, IsInterrupted: false, Agent: "", Model: "", Failure: ""}
}

func getAnswer(turn conversation.Turn) conversation.Message {
	return conversation.Message{ID: turn.Reference.AnswerID, RunID: turn.Reference.RunID, Sequence: turn.GetSequence(), ParentID: turn.Reference.QuestionID,
		Role: "assistant", Text: turn.Answer, At: turn.AnsweredAt, Status: turn.Status, IsInterrupted: false, Agent: turn.Agent, Model: turn.Model, Failure: turn.Failure}
}
