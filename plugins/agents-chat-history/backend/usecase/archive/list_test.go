package archive_test

import (
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/usecase/archive"
)

func TestTheCursorSurvivesMessagesAndDeletions(t *testing.T) {
	a, _, clock := createArchive()
	ids := []string{chatID, otherID, "00000000-0000-4000-8000-000000000009"}
	for _, id := range ids {
		question := createQuestion()
		question.ChatID = id
		begin(t, a, question)
		finishQuestion(t, a, id)
		clock.Advance(time.Minute)
	}
	first, err := a.ListChats(t.Context(), archive.Query{Limit: 2})
	if err != nil || len(first.Chats) != 2 {
		t.Fatalf("first page: %+v, %v", first, err)
	}
	next := createContinuation()
	next.ChatID = ids[2]
	begin(t, a, next)
	if err := a.Delete(t.Context(), ids[1]); err != nil {
		t.Fatal(err)
	}
	second, err := a.ListChats(t.Context(), archive.Query{Limit: 2, Cursor: first.NextCursor})
	if err != nil || len(second.Chats) != 1 || second.Chats[0].ChatID != ids[0] || second.NextCursor != "" {
		t.Fatalf("second page: %+v, %v", second, err)
	}
}
