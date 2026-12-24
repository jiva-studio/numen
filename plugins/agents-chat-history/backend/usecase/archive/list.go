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

const (
	descending  = "desc"
	messageDate = "lastMessageAt"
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

func (q Query) getCursor(vaultID string, revision uint64, id string) string {
	raw := fmt.Sprintf("%s\x00%s\x00%s\x00%d\x00%s", vaultID, q.Sort, q.Order, revision, id)
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

func (q Query) getStart(vaultID string, revision uint64, rows []conversation.Summary) (int, error) {
	if q.Cursor == "" {
		return 0, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(q.Cursor)
	if err != nil {
		return 0, conversation.ErrInvalid
	}
	id := string(raw[strings.LastIndexByte(string(raw), 0)+1:])
	if !conversation.IsID(id) {
		return 0, conversation.ErrInvalid
	}
	if q.Cursor != q.getCursor(vaultID, revision, id) {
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
	rows := query.getSummaries(catalog)
	start, err := query.getStart(a.vaultID, catalog.Revision, rows)
	if err != nil {
		return List{}, err
	}
	end := min(len(rows), start+query.Limit)
	page := List{Chats: rows[start:end], Revision: catalog.Revision, NextCursor: ""}
	if end < len(rows) {
		page.NextCursor = query.getCursor(a.vaultID, catalog.Revision, rows[end-1].ChatID)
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
