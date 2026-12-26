package archive

import (
	"cmp"
	"context"
	"encoding/base64"
	"slices"
	"strings"
	"time"

	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
)

const (
	descending  = "desc"
	messageDate = "lastMessageAt"
	cursorParts = 5
)

// Query orders a page of chat summaries.
type Query struct {
	Sort   string
	Order  string
	Limit  int
	Cursor string
}

// List is a view of one catalog revision.
type List struct {
	Chats      []conversation.Summary
	Revision   uint64
	NextCursor string
}

func getLimit(limit int) (int, error) {
	if limit < 0 || limit > 100 {
		return 0, conversation.ErrInvalid
	}
	if limit == 0 {
		return 20, nil
	}
	return limit, nil
}

func (q Query) normalize() (Query, error) {
	if q.Sort == "" {
		q.Sort = messageDate
	}
	if q.Order == "" {
		q.Order = descending
	}
	if q.Sort != messageDate && q.Sort != "lastModifiedAt" || q.Order != "asc" && q.Order != descending {
		return Query{}, conversation.ErrInvalid
	}
	limit, err := getLimit(q.Limit)
	q.Limit = limit
	return q, err
}

func (q Query) getDate(s conversation.Summary) time.Time {
	if q.Sort == "lastModifiedAt" {
		return s.LastModifiedAt
	}
	return s.LastMessageAt
}

func (q Query) compare(left, right conversation.Summary) int {
	order := q.getDate(left).Compare(q.getDate(right))
	if q.Order == descending {
		order = -order
	}
	if order == 0 {
		return cmp.Compare(left.ChatID, right.ChatID)
	}
	return order
}

// getScope is the part of a cursor that binds it to one vault and ordering.
func (q Query) getScope(vaultID string) string {
	return vaultID + "\x00" + q.Sort + "\x00" + q.Order + "\x00"
}

func (q Query) getCursor(vaultID string, last conversation.Summary) string {
	raw := q.getScope(vaultID) + q.getDate(last).UTC().Format(time.RFC3339Nano) + "\x00" + last.ChatID
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

// getStart finds the first row after the date and chat ID of the cursor, whether that chat still exists or not.
func (q Query) getStart(vaultID string, rows []conversation.Summary) (int, error) {
	if q.Cursor == "" {
		return 0, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(q.Cursor)
	if err != nil {
		return 0, conversation.ErrInvalid
	}
	parts := strings.Split(string(raw), "\x00")
	if len(parts) != cursorParts || !conversation.IsID(parts[cursorParts-1]) {
		return 0, conversation.ErrInvalid
	}
	date, err := time.Parse(time.RFC3339Nano, parts[cursorParts-2])
	if err != nil {
		return 0, conversation.ErrInvalid
	}
	if !strings.HasPrefix(string(raw), q.getScope(vaultID)) {
		return 0, conversation.ErrConflict
	}
	last := conversation.Summary{ChatID: parts[cursorParts-1], LastMessageAt: date, LastModifiedAt: date,
		CreatedAt: time.Time{}, Title: "", Revision: 0}
	start, isListed := slices.BinarySearchFunc(rows, last, q.compare)
	if isListed {
		start++
	}
	return start, nil
}

// ListChats reads metadata only. A cursor stays valid across changes of the catalog.
func (a *Archive) ListChats(ctx context.Context, query Query) (List, error) {
	query, err := query.normalize()
	if err != nil {
		return List{}, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	catalog, err := a.readCatalog(ctx)
	if err != nil {
		return List{}, err
	}
	rows := query.getSummaries(catalog)
	start, err := query.getStart(a.vaultID, rows)
	if err != nil {
		return List{}, err
	}
	end := min(len(rows), start+query.Limit)
	page := List{Chats: rows[start:end], Revision: catalog.Revision, NextCursor: ""}
	if end < len(rows) {
		page.NextCursor = query.getCursor(a.vaultID, rows[end-1])
	}
	return page, nil
}

func (q Query) getSummaries(catalog conversation.Catalog) []conversation.Summary {
	rows := make([]conversation.Summary, 0, len(catalog.Chats))
	for _, chat := range catalog.Chats {
		rows = append(rows, chat.Summary)
	}
	slices.SortFunc(rows, q.compare)
	return rows
}
