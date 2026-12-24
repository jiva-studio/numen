package archive

import (
	"context"
	"crypto/sha256"
	"unicode/utf8"

	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/ports"
)

type publicationLocator ports.Locator

// ReadFragment validates a locator against an open vault and its current generation.
func (v *Vaults) ReadFragment(ctx context.Context, vaultID string, locator ports.Locator) (string, error) {
	v.mu.Lock()
	q, preference, lifetime := v.queues[vaultID], v.search, v.ctx
	v.mu.Unlock()
	if q == nil || !preference.IsEnabled || lifetime.Err() != nil {
		return "", conversation.ErrConflict
	}
	text, err := q.readFragment(ctx, publicationLocator(locator))
	if err != nil {
		return "", err
	}
	if !v.CanPublish(preference) || lifetime.Err() != nil {
		return "", conversation.ErrConflict
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	return text, nil
}

func (q *publicationQueue) readFragment(ctx context.Context, locator publicationLocator) (string, error) {
	q.mu.Lock()
	generation, state := q.generation, q.accepted[locator.ChatID]
	q.mu.Unlock()
	if generation == 0 || generation != locator.Generation {
		return "", conversation.ErrConflict
	}
	return readCurrentFragment(ctx, q.archive, locator, state)
}

func readCurrentFragment(ctx context.Context, a *Archive, locator publicationLocator, state publicationState) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	catalog, err := a.records.ReadCatalog(ctx)
	if err != nil {
		return "", err
	}
	chat, ok := catalog.Chats[locator.ChatID]
	if !ok || !locator.isCurrent(chat, state) {
		return "", conversation.ErrConflict
	}
	return readVisibleText(ctx, a.records, chat, locator)
}

func (l publicationLocator) isCurrent(chat conversation.Chat, state publicationState) bool {
	return l.Revision != 0 && (l.Revision == chat.Summary.Revision ||
		(l.Revision == state.revision && state.seenRevision == chat.Summary.Revision))
}

func readVisibleText(ctx context.Context, records ports.Records, chat conversation.Chat, locator publicationLocator) (string, error) {
	if locator.Selector == "" {
		return locator.readRange(chat.Summary.Title)
	}
	pos, err := getPosition(chat.Turns, locator.Selector)
	if err != nil {
		return "", err
	}
	isAnswer := pos%2 == 1
	turn, err := records.ReadTurn(ctx, locator.ChatID, pos/2, isAnswer)
	if err != nil {
		return "", err
	}
	if turn.Reference != chat.Turns[pos/2] {
		return "", conversation.ErrCorrupt
	}
	if !isAnswer {
		return locator.readRange(turn.Question)
	}
	if !isVisibleAnswer(turn.Status) {
		return "", conversation.ErrConflict
	}
	return locator.readRange(turn.Answer)
}

func (l publicationLocator) readRange(text string) (string, error) {
	if l.Start < 0 || l.Length <= 0 || l.Length > publicationBytes || l.Start > len(text)-l.Length {
		return "", conversation.ErrInvalid
	}
	part := text[l.Start : l.Start+l.Length]
	if !utf8.ValidString(part) || sha256.Sum256([]byte(part)) != l.Hash {
		return "", conversation.ErrConflict
	}
	return part, nil
}
