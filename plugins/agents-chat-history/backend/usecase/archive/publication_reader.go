package archive

import (
	"context"
	"crypto/sha256"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/ports"
)

type publicationLocator ports.Locator

type FragmentRead struct {
	Text     string
	Title    string
	Revision uint64
	Offset   int
}

// ReadFragment validates a locator against an open vault and its current generation.
func (v *Vaults) ReadFragment(ctx context.Context, vaultID string, locator ports.Locator) (FragmentRead, error) {
	v.mu.Lock()
	q, preference := v.queues[vaultID], v.search
	v.mu.Unlock()
	if q == nil || !preference.IsEnabled || v.isClosed() {
		return FragmentRead{}, conversation.ErrConflict
	}
	text, err := q.readFragment(ctx, publicationLocator(locator))
	if err != nil {
		return FragmentRead{}, err
	}
	if !v.CanPublish(preference) || v.isClosed() {
		return FragmentRead{}, conversation.ErrConflict
	}
	if err := ctx.Err(); err != nil {
		return FragmentRead{}, err
	}
	return text, nil
}

func (q *publicationQueue) readFragment(ctx context.Context, locator publicationLocator) (FragmentRead, error) {
	q.mu.Lock()
	generation, state := q.generation, q.accepted[locator.ChatID]
	q.mu.Unlock()
	if generation == 0 || generation != locator.Generation {
		return FragmentRead{}, conversation.ErrConflict
	}
	return readCurrentFragment(ctx, q.source, locator, state)
}

func readCurrentFragment(ctx context.Context, a publicationSource, locator publicationLocator, state publicationState) (FragmentRead, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	catalog, err := a.records.ReadCatalog(ctx)
	if err != nil {
		return FragmentRead{}, err
	}
	chat, ok := catalog.Chats[locator.ChatID]
	if !ok || !locator.isCurrent(chat, state) {
		return FragmentRead{}, conversation.ErrConflict
	}
	fragment, err := readVisibleText(ctx, a.records, chat, locator)
	if err != nil {
		return FragmentRead{}, err
	}
	fragment.Title = chat.Summary.Title
	fragment.Revision = chat.Summary.Revision
	return fragment, nil
}

func (l publicationLocator) isCurrent(chat conversation.Chat, state publicationState) bool {
	return l.Revision != 0 && (l.Revision == chat.Summary.Revision ||
		(l.Revision == state.revision && state.seenRevision == chat.Summary.Revision))
}

func readVisibleText(ctx context.Context, records ports.Records, chat conversation.Chat, locator publicationLocator) (FragmentRead, error) {
	if locator.Selector == "" {
		return locator.readRange(chat.Summary.Title)
	}
	pos, err := getPosition(chat.Turns, locator.Selector)
	if err != nil {
		return FragmentRead{}, err
	}
	isAnswer := pos%2 == 1
	turn, err := records.ReadTurn(ctx, locator.ChatID, pos/2, isAnswer)
	if err != nil {
		return FragmentRead{}, err
	}
	if turn.Reference != chat.Turns[pos/2] {
		return FragmentRead{}, conversation.ErrCorrupt
	}
	if !isAnswer {
		return locator.readRange(turn.Question)
	}
	if !isVisibleAnswer(turn.Status) {
		return FragmentRead{}, conversation.ErrConflict
	}
	return locator.readRange(turn.Answer)
}

func (l publicationLocator) readRange(text string) (FragmentRead, error) {
	if l.Start < 0 || l.Length <= 0 || l.Length > publicationBytes || l.Start > len(text)-l.Length {
		return FragmentRead{}, conversation.ErrInvalid
	}
	part := text[l.Start : l.Start+l.Length]
	if !utf8.ValidString(part) || sha256.Sum256([]byte(part)) != l.Hash {
		return FragmentRead{}, conversation.ErrConflict
	}
	offset := 0
	for _, r := range text[:l.Start] {
		offset += utf16.RuneLen(r)
	}
	return FragmentRead{Text: part, Offset: offset}, nil
}
