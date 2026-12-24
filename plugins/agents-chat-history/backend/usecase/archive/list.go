package archive

import (
	"cmp"
	"context"
	"encoding/base64"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
)

const descending = "desc"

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
		q.Sort = "lastMessageAt"
	}
	if q.Order == "" {
		q.Order = descending
	}
	if q.Sort != "lastMessageAt" && q.Sort != "lastModifiedAt" || q.Order != "asc" && q.Order != descending {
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

func (a *Archive) getCursor(query Query, revision uint64, id string) string {
	raw := fmt.Sprintf("%s\x00%s\x00%s\x00%d\x00%s", a.vaultID, query.Sort, query.Order, revision, id)
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

func (a *Archive) getStart(query Query, revision uint64, rows []conversation.Summary) (int, error) {
	if query.Cursor == "" {
		return 0, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(query.Cursor)
	if err != nil {
		return 0, conversation.ErrInvalid
	}
	id := string(raw[strings.LastIndexByte(string(raw), 0)+1:])
	if !conversation.IsID(id) {
		return 0, conversation.ErrInvalid
	}
	if query.Cursor != a.getCursor(query, revision, id) {
		return 0, conversation.ErrConflict
	}
	for i, row := range rows {
		if row.ChatID == id {
			return i + 1, nil
		}
	}
	return 0, conversation.ErrConflict
}

// ListChats reads metadata only. A changed catalog requires a new first page.
func (a *Archive) ListChats(ctx context.Context, query Query) (List, error) {
	query, err := query.normalize()
	if err != nil {
		return List{}, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	catalog, err := a.records.ReadCatalog(ctx)
	if err != nil {
		return List{}, err
	}
	rows := make([]conversation.Summary, 0, len(catalog.Chats))
	for _, chat := range catalog.Chats {
		rows = append(rows, chat.Summary)
	}
	slices.SortFunc(rows, query.compare)
	start, err := a.getStart(query, catalog.Revision, rows)
	if err != nil {
		return List{}, err
	}
	end := min(len(rows), start+query.Limit)
	page := List{Chats: rows[start:end], Revision: catalog.Revision, NextCursor: ""}
	if end < len(rows) {
		page.NextCursor = a.getCursor(query, catalog.Revision, rows[end-1].ChatID)
	}
	return page, nil
}
