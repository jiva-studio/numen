package archive

import (
	"context"

	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
)

const maxHits = 50

// Search restricts a lexical query to one chat when ChatID is set.
type Search struct {
	Query  string
	ChatID string
}

// Hit identifies either a title or the first matching stretch of a visible message.
type Hit struct {
	ChatID    string
	MessageID string
	Title     string
	Excerpt   string
}

// SearchChats visits the newest chats and messages first, reading one turn at a time.
func SearchChats(ctx context.Context, a *Archive, search Search) ([]Hit, error) {
	matcher, err := search.getMatcher()
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	hits := make([]Hit, 0, maxHits)
	if matcher.IsEmpty() {
		return hits, nil
	}
	catalog, err := readSearchCatalog(ctx, a)
	if err != nil {
		return nil, err
	}
	rows, err := search.getRows(catalog)
	if err != nil {
		return nil, err
	}
	for _, summary := range rows {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		chat := catalog.Chats[summary.ChatID]
		hits, err = searchChat(ctx, a, matcher, chat, hits)
		if err != nil {
			return nil, err
		}
		if len(hits) == maxHits {
			break
		}
	}
	if err := checkSearchRevision(ctx, a, catalog.Revision); err != nil {
		return nil, err
	}
	return hits, nil
}

func (s Search) getMatcher() (conversation.Matcher, error) {
	if s.ChatID != "" && !conversation.IsID(s.ChatID) {
		return conversation.Matcher{}, conversation.ErrInvalid
	}
	return conversation.NewMatcher(s.Query)
}

func checkSearchRevision(ctx context.Context, a *Archive, revision uint64) error {
	current, err := readSearchCatalog(ctx, a)
	if err != nil {
		return err
	}
	if current.Revision != revision {
		return conversation.ErrConflict
	}
	return ctx.Err()
}

func readSearchCatalog(ctx context.Context, a *Archive) (conversation.Catalog, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.records.ReadCatalog(ctx)
}

func (s Search) getRows(catalog conversation.Catalog) ([]conversation.Summary, error) {
	if s.ChatID == "" {
		return (Query{Sort: messageDate, Order: descending, Limit: 0, Cursor: ""}).getSummaries(catalog), nil
	}
	chat, ok := catalog.Chats[s.ChatID]
	if !ok {
		return nil, conversation.ErrMissing
	}
	return []conversation.Summary{chat.Summary}, nil
}

func searchChat(ctx context.Context, a *Archive, matcher conversation.Matcher, chat conversation.Chat, hits []Hit) ([]Hit, error) {
	for pos := len(chat.Turns) - 1; pos >= 0 && len(hits) < maxHits; pos-- {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		matches, err := searchTurn(ctx, a, matcher, chat, pos)
		if err != nil {
			return nil, err
		}
		hits = append(hits, matches[:min(len(matches), maxHits-len(hits))]...)
	}
	return hits, nil
}

func searchTurn(ctx context.Context, a *Archive, matcher conversation.Matcher, chat conversation.Chat, pos int) ([]Hit, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	id := chat.Summary.ChatID
	turn, err := a.records.ReadTurn(ctx, id, pos, false)
	if err != nil {
		return nil, err
	}
	if turn.Reference != chat.Turns[pos] || turn.Summary.Revision > chat.Summary.Revision {
		return nil, conversation.ErrConflict
	}
	var hits []Hit
	if pos == len(chat.Turns)-1 && matcher.HasMatch(chat.Summary.Title) {
		hits = append(hits, Hit{ChatID: id, Title: chat.Summary.Title, MessageID: "", Excerpt: conversation.GetQuestionExcerpt(turn.Question)})
	}
	answer, err := findAnswer(ctx, a, matcher, turn, pos)
	if err != nil {
		return nil, err
	}
	if answer != "" {
		hits = append(hits, Hit{ChatID: id, Title: chat.Summary.Title, MessageID: turn.Reference.AnswerID, Excerpt: answer})
	}
	if question := matcher.ReadPart(turn.Question, true); question != "" {
		hits = append(hits, Hit{ChatID: id, Title: chat.Summary.Title, MessageID: turn.Reference.QuestionID, Excerpt: question})
	}
	return hits, nil
}

func findAnswer(ctx context.Context, a *Archive, matcher conversation.Matcher, turn conversation.Turn, pos int) (string, error) {
	for part := range turn.Parts {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		text, err := a.records.ReadPart(ctx, turn.Summary.ChatID, pos, part)
		if err != nil {
			return "", err
		}
		if excerpt := matcher.ReadPart(text, false); excerpt != "" {
			return excerpt, nil
		}
	}
	return matcher.ReadPart(turn.Answer, true), nil
}
