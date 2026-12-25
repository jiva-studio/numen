package archive

import (
	"context"
	"crypto/sha256"
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
)

// Output is the final answer and outcome of one run.
type Output struct {
	ChatID   string
	RunID    string
	Sequence uint64
	Text     string
	Status   string
	Failure  string
	Agent    string
	Model    string
}

func (o Output) getDigest() string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%q %q %q %q %q", o.Text, o.Status, o.Failure, o.Agent, o.Model))))
}

func (o Output) isValid() bool {
	if !conversation.IsID(o.ChatID) || !conversation.IsID(o.RunID) || o.Sequence != 1 || !utf8.ValidString(o.Text) {
		return false
	}
	switch o.Status {
	case conversation.Completed, conversation.Stopped:
		return o.Failure == ""
	case conversation.Interrupted:
		return o.Text == "" && o.Failure == ""
	case conversation.Failed:
		return o.Failure != ""
	default:
		return false
	}
}

// FinishTurn commits the complete visible answer and outcome together.
func (a *Archive) FinishTurn(ctx context.Context, output Output) error {
	if !output.isValid() {
		return conversation.ErrInvalid
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	err := a.saveOutput(ctx, output)
	run := a.active[output.ChatID]
	if run.runID != output.RunID {
		return err
	}
	if err != nil {
		run.isInterrupted = true
		a.active[output.ChatID] = run
		return err
	}
	delete(a.active, output.ChatID)
	return nil
}

func (a *Archive) saveOutput(ctx context.Context, output Output) error {
	catalog, err := a.records.ReadCatalog(ctx)
	if err != nil {
		return err
	}
	chat, ok := catalog.Chats[output.ChatID]
	if !ok {
		return conversation.ErrMissing
	}
	pos := len(chat.Turns) - 1
	if chat.Turns[pos].RunID != output.RunID {
		return conversation.ErrConflict
	}
	turn, err := a.records.ReadTurn(ctx, output.ChatID, pos)
	if err != nil {
		return err
	}
	digest := output.getDigest()
	if turn.Sequence == output.Sequence && digest == turn.FinishDigest {
		return nil
	}
	if turn.Status != conversation.Pending || turn.Sequence != 0 {
		return conversation.ErrConflict
	}
	return a.save(ctx, catalog, pos, output.apply(turn, digest, a.clock.Now().UTC()))
}

func (o Output) apply(turn conversation.Turn, digest string, now time.Time) conversation.Turn {
	if turn.AnsweredAt.IsZero() && o.Text != "" {
		turn.AnsweredAt = now
		turn.Summary.LastMessageAt = now
	}
	turn.Summary.LastModifiedAt = now
	turn.Answer = o.Text
	turn.Status = o.Status
	turn.Failure = o.Failure
	turn.Sequence = o.Sequence
	turn.FinishDigest = digest
	if o.Agent != "" {
		turn.Agent = o.Agent
	}
	if o.Model != "" {
		turn.Model = o.Model
	}
	return turn
}
