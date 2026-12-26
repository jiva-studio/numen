package archive

import (
	"context"
	"crypto/sha256"

	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/ports"
)

// readChanges adds the name and at most one turn to a job, which is sent and acknowledged within
// one publication timeout. The chat keeps its revision as unseen until its last turn is read.
func readChanges(ctx context.Context, records ports.Records, chat conversation.Chat, job *publication, state *publicationState) error {
	summary := chat.Summary
	if summary.Title != state.title {
		job.Sources = append(job.Sources, ports.Source{
			ID: job.ChatID, RunID: "", Ordinal: -1, Name: summary.Title, Hash: sha256.Sum256([]byte(summary.Title)),
		})
		state.title = summary.Title
	}
	if state.nextTurn < len(chat.Turns) {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := readPublicationTurn(ctx, records, chat, job, state); err != nil {
			return err
		}
	}
	if state.nextTurn == len(chat.Turns) || state.hasQuestion {
		state.seenRevision = summary.Revision
	}
	return nil
}

func readPublicationTurn(ctx context.Context, records ports.Records, chat conversation.Chat, job *publication, state *publicationState) error {
	pos := state.nextTurn
	turn, err := records.ReadTurn(ctx, job.ChatID, pos)
	if err != nil {
		return err
	}
	if turn.Reference != chat.Turns[pos] {
		return conversation.ErrCorrupt
	}
	if !state.hasQuestion {
		job.addMessage(getQuestion(turn), 2*pos)
	}
	state.hasQuestion = turn.Status == conversation.Pending
	if state.hasQuestion {
		return nil
	}
	if !isVisibleAnswer(turn.Status) {
		return conversation.ErrCorrupt
	}
	state.nextTurn++
	if turn.Answer != "" {
		job.addMessage(getAnswer(turn), 2*pos+1)
	}
	return nil
}

func isVisibleAnswer(status string) bool {
	return status == conversation.Completed || status == conversation.Stopped ||
		status == conversation.Interrupted || status == conversation.Failed
}

func (job *publication) addMessage(message conversation.Message, ordinal int) {
	job.Sources = append(job.Sources, ports.Source{
		ID: message.ID, RunID: message.RunID, Ordinal: ordinal, Name: "", Hash: sha256.Sum256([]byte(message.Text)),
	})
}
