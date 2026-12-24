package chatwire_test

import (
	"testing"

	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/api"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/usecase/archive"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/wire/chatwire"
)

func TestChatRevisionAndMessageStatesSurviveTheWire(t *testing.T) {
	summary := conversation.Summary{Revision: 3}
	list := chatwire.WriteList(archive.List{Chats: []conversation.Summary{summary}, Revision: 7})
	if list.Chats[0].SourceRevision != 3 || list.Revision != 7 {
		t.Fatalf("list: %+v", list)
	}
	for _, tc := range []struct {
		status string
		want   api.Status
	}{
		{conversation.Pending, api.StatusPending},
		{conversation.Completed, api.StatusCompleted},
		{conversation.Stopped, api.StatusStopped},
		{conversation.Interrupted, api.StatusInterrupted},
		{conversation.Failed, api.StatusFailed},
	} {
		page := chatwire.WritePage(archive.Page{Summary: summary, Revision: 7, Messages: []conversation.Message{
			{Role: "user", Status: conversation.Completed},
			{Role: "assistant", Status: tc.status},
		}})
		if page.Chat.SourceRevision != 3 || page.Revision != 7 || page.Messages[0].Role != api.RoleUser ||
			page.Messages[1].Role != api.RoleAssistant || page.Messages[1].Status != tc.want {
			t.Fatalf("page: %+v", page)
		}
	}
}
