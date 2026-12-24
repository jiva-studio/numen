package archive

import (
	"context"
	"crypto/sha256"
	"unicode/utf8"

	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/ports"
)

const publicationBytes = 4096

type publicationFragment = ports.Fragment

func readChanges(ctx context.Context, records ports.Records, chat conversation.Chat, job *publication, state *publicationState) error {
	summary := chat.Summary
	if summary.Title != state.title {
		job.addText(publicationFragment{Selector: "", RunID: "", Turn: -1, Author: "", At: summary.CreatedAt.UTC(),
			Revision: job.Revision, Start: 0, Text: summary.Title, Hash: [sha256.Size]byte{}})
		state.title = summary.Title
	}
	for state.nextTurn < len(chat.Turns) {
		if err := readPublicationTurn(ctx, records, chat, job, state); err != nil {
			return err
		}
		if state.hasQuestion {
			break
		}
	}
	state.seenRevision = summary.Revision
	if len(job.Fragments) != 0 {
		state.revision = summary.Revision
	}
	return nil
}

func readPublicationTurn(ctx context.Context, records ports.Records, chat conversation.Chat, job *publication, state *publicationState) error {
	pos := state.nextTurn
	turn, err := records.ReadTurn(ctx, job.ChatID, pos, false)
	if err != nil {
		return err
	}
	if turn.Reference != chat.Turns[pos] {
		return conversation.ErrCorrupt
	}
	if !state.hasQuestion {
		job.addText(publicationFragment{Selector: turn.Reference.QuestionID, RunID: turn.Reference.RunID, Turn: pos,
			Author: "user", At: turn.WrittenAt.UTC(), Revision: job.Revision, Start: 0, Text: turn.Question, Hash: [sha256.Size]byte{}})
	}
	state.hasQuestion = turn.Status == conversation.Pending
	if state.hasQuestion {
		return nil
	}
	state.nextTurn++
	return addVisibleAnswer(ctx, records, job, pos, turn)
}

func addVisibleAnswer(ctx context.Context, records ports.Records, job *publication, pos int, turn conversation.Turn) error {
	if !isVisibleAnswer(turn.Status) {
		return conversation.ErrCorrupt
	}
	if turn.Parts > 0 {
		full, err := records.ReadTurn(ctx, job.ChatID, pos, true)
		if err != nil {
			return err
		}
		turn = full
	}
	author := turn.Agent
	if author == "" {
		author = "assistant"
	}
	job.addText(publicationFragment{Selector: turn.Reference.AnswerID, RunID: turn.Reference.RunID, Turn: pos,
		Author: author, At: turn.AnsweredAt.UTC(), Revision: job.Revision, Start: 0, Text: turn.Answer, Hash: [sha256.Size]byte{}})
	return nil
}

func isVisibleAnswer(status string) bool {
	return status == conversation.Completed || status == conversation.Stopped ||
		status == conversation.Interrupted || status == conversation.Failed
}

func (job *publication) addText(fragment publicationFragment) {
	text := fragment.Text
	for start := 0; start < len(text); {
		end := min(start+publicationBytes, len(text))
		for end < len(text) && !utf8.RuneStart(text[end]) {
			end--
		}
		fragment.Start = start
		fragment.Text = text[start:end]
		fragment.Hash = sha256.Sum256([]byte(fragment.Text))
		job.Fragments = append(job.Fragments, fragment)
		start = end
	}
}
