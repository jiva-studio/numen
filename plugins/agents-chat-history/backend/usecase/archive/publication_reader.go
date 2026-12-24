package archive

import (
	"context"
	"crypto/sha256"

	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/ports"
)

// ReadSource returns one complete source from the current archive.
func (v *Vaults) ReadSource(ctx context.Context, vaultID string, locator ports.Locator) (ports.SourceText, error) {
	v.mu.Lock()
	q, preference := v.queues[vaultID], v.search
	v.mu.Unlock()
	if q == nil || !preference.IsEnabled || v.isClosed() {
		return ports.SourceText{}, conversation.ErrConflict
	}
	source, err := q.readSource(ctx, locator)
	if err != nil {
		return ports.SourceText{}, err
	}
	if !v.CanPublish(preference) || v.isClosed() {
		return ports.SourceText{}, conversation.ErrConflict
	}
	if err := ctx.Err(); err != nil {
		return ports.SourceText{}, err
	}
	return source, nil
}

func (q *publicationQueue) readSource(ctx context.Context, locator ports.Locator) (ports.SourceText, error) {
	q.mu.Lock()
	generation := q.generation
	q.mu.Unlock()
	if generation == 0 || generation != locator.Generation {
		return ports.SourceText{}, conversation.ErrConflict
	}
	a := q.source
	a.mu.Lock()
	defer a.mu.Unlock()
	catalog, err := a.records.ReadCatalog(ctx)
	if err != nil {
		return ports.SourceText{}, err
	}
	chat, ok := catalog.Chats[locator.ChatID]
	if !ok || catalog.Deleted[locator.ChatID] {
		return ports.SourceText{}, conversation.ErrConflict
	}
	if locator.SourceID == locator.ChatID {
		if sha256.Sum256([]byte(chat.Summary.Title)) != locator.Hash {
			return ports.SourceText{}, conversation.ErrConflict
		}
		return ports.SourceText{Title: chat.Summary.Title, At: chat.Summary.CreatedAt, Ordinal: -1,
			Text: "", Author: "", RunID: ""}, nil
	}
	return readMessageSource(ctx, a.records, chat, locator)
}

func readMessageSource(ctx context.Context, records ports.Records, chat conversation.Chat, locator ports.Locator) (ports.SourceText, error) {
	pos, err := getPosition(chat.Turns, locator.SourceID)
	if err != nil {
		return ports.SourceText{}, err
	}
	turn, err := records.ReadTurn(ctx, locator.ChatID, pos/2)
	if err != nil {
		return ports.SourceText{}, err
	}
	if turn.Reference != chat.Turns[pos/2] {
		return ports.SourceText{}, conversation.ErrCorrupt
	}
	message := getQuestion(turn)
	if pos%2 == 1 {
		if !isVisibleAnswer(turn.Status) || turn.Answer == "" {
			return ports.SourceText{}, conversation.ErrConflict
		}
		message = getAnswer(turn)
	}
	if sha256.Sum256([]byte(message.Text)) != locator.Hash {
		return ports.SourceText{}, conversation.ErrConflict
	}
	author := message.Role
	if message.Agent != "" {
		author = message.Agent
	}
	return ports.SourceText{
		Text: message.Text, Title: chat.Summary.Title, Author: author,
		At: message.At, Ordinal: pos, RunID: message.RunID,
	}, nil
}
