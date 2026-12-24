package archive

import (
	"context"
	"crypto/sha256"
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
)

// Output is one numbered update. The final update includes its outcome.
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
	if !conversation.IsID(o.ChatID) || !conversation.IsID(o.RunID) || o.Sequence == 0 || !utf8.ValidString(o.Text) {
		return false
	}
	switch o.Status {
	case conversation.Pending:
		return o.Text != "" && o.Failure == ""
	case conversation.Completed, conversation.Stopped:
		return o.Failure == ""
	case conversation.Interrupted:
		return o.Text == ""
	case conversation.Failed:
		return o.Failure != ""
	default:
		return false
	}
}

// AppendOutput persists visible text of a running answer.
func (a *Archive) AppendOutput(ctx context.Context, output Output) error {
	output.Status = conversation.Pending
	return a.saveOutput(ctx, output)
}

// FinishTurn commits the last text and outcome together.
func (a *Archive) FinishTurn(ctx context.Context, output Output) error {
	if output.Status == conversation.Pending {
		return conversation.ErrInvalid
	}
	return a.saveOutput(ctx, output)
}

func (a *Archive) saveOutput(ctx context.Context, output Output) error {
	if !output.isValid() {
		return conversation.ErrInvalid
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	catalogue, err := a.records.ReadCatalogue(ctx)
	if err != nil {
		return err
	}
	chat, ok := catalogue.Chats[output.ChatID]
	if !ok {
		return conversation.ErrMissing
	}
	pos := len(chat.Turns) - 1
	if chat.Turns[pos].RunID != output.RunID {
		return conversation.ErrConflict
	}
	turn, err := a.records.ReadTurn(ctx, output.ChatID, pos, false)
	if err != nil {
		return err
	}
	digest := output.getDigest()
	if turn.Sequence != output.Sequence || digest != turn.LastChunk {
		if turn.Status != conversation.Pending || output.Sequence != turn.Sequence+1 {
			return conversation.ErrConflict
		}
		turn = output.apply(turn, digest, a.clock.Now().UTC())
		if err := a.save(ctx, catalogue, pos, turn); err != nil {
			return err
		}
	}
	if turn.Status != conversation.Pending {
		delete(a.active, output.ChatID)
	}
	return nil
}

func (output Output) apply(turn conversation.Turn, digest string, now time.Time) conversation.Turn {
	if turn.AnsweredAt.IsZero() && output.Text != "" {
		turn.AnsweredAt = now
		turn.Summary.LastMessageAt = now
	}
	turn.Summary.LastModifiedAt = now
	turn.Answer += output.Text
	turn.Status = output.Status
	turn.Failure = output.Failure
	turn.Sequence = output.Sequence
	turn.LastChunk = digest
	if output.Agent != "" {
		turn.Agent = output.Agent
	}
	if output.Model != "" {
		turn.Model = output.Model
	}
	return turn
}
