package service

import (
	"context"
	"errors"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/chataddress"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/usecase/archive"
)

type chatListInput struct {
	Sort   string `json:"sort,omitempty" jsonschema:"lastMessageAt (default) or lastModifiedAt"`
	Order  string `json:"order,omitempty" jsonschema:"desc (default) or asc"`
	Limit  *int   `json:"limit,omitempty" jsonschema:"Page size from 1 to 100 (default 20)"`
	Cursor string `json:"cursor,omitempty" jsonschema:"nextCursor from the previous page with the same sort and order"`
}

type chatListItem struct {
	ChatID         string    `json:"chatId"`
	Title          string    `json:"title"`
	CreatedAt      time.Time `json:"createdAt"`
	LastMessageAt  time.Time `json:"lastMessageAt"`
	LastModifiedAt time.Time `json:"lastModifiedAt"`
	Link           string    `json:"link"`
}

type chatListOutput struct {
	Chats      []chatListItem `json:"chats"`
	NextCursor string         `json:"nextCursor,omitempty"`
}

func (h *histories) registerTools(registry *tools.Registry, config *server.LifecycleServer) error {
	return tools.Add(registry, tools.Spec{
		Name: "chat_list", Title: "List chats",
		Description: "List saved chats in the current vault by last message or last modification. Returns titles, dates in UTC and links to whole chats.",
		Effect:      tools.ReadOnly, Requires: []string{"vault:read"},
		IsOffered: func(context.Context) bool {
			enabled, ok := config.GetConfig("toolsEnabled")
			return !ok || enabled == "true"
		},
		Instructions: []string{"Use each chat's link as chat_list returns it to open the conversation."},
	}, h.listChatTool)
}

func (h *histories) listChatTool(ctx context.Context, input chatListInput) (chatListOutput, error) {
	vaultID := domain.VaultID(tools.GetVault(ctx))
	if vaultID == "" {
		return chatListOutput{}, errors.New("a vault is required")
	}
	query := archive.Query{Sort: input.Sort, Order: input.Order, Cursor: input.Cursor, Limit: 0}
	if input.Limit != nil {
		if *input.Limit < 1 || *input.Limit > 100 {
			return chatListOutput{}, errors.New("limit must be between 1 and 100")
		}
		query.Limit = *input.Limit
	}
	page, err := h.vaults.GetArchive(ctx, string(vaultID)).ListChats(ctx, query)
	if err != nil {
		return chatListOutput{}, getToolError(err)
	}
	return writeChatList(page)
}

func writeChatList(page archive.List) (chatListOutput, error) {
	result := chatListOutput{Chats: make([]chatListItem, len(page.Chats)), NextCursor: page.NextCursor}
	for i, chat := range page.Chats {
		link, err := chataddress.Format(chat.ChatID, "")
		if err != nil {
			return chatListOutput{}, err
		}
		result.Chats[i] = chatListItem{
			ChatID: chat.ChatID, Title: chat.Title, Link: link, CreatedAt: chat.CreatedAt.UTC(),
			LastMessageAt: chat.LastMessageAt.UTC(), LastModifiedAt: chat.LastModifiedAt.UTC(),
		}
	}
	return result, nil
}
