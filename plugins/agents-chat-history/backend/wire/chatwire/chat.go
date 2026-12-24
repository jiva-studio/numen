// Package chatwire translates between archive values and the history API.
package chatwire

import (
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/api"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/usecase/archive"
)

func ReadStart(req api.BeginTurnRequest) archive.Start {
	return archive.Start{ChatID: req.ChatID, ParentID: req.ParentID, Text: req.Text, Agent: req.Agent, Model: req.Model,
		Reference: conversation.Reference{RunID: req.RunID, QuestionID: req.QuestionID, AnswerID: req.AnswerID}}
}

func WriteReceipt(receipt archive.Receipt) api.BeginTurnResponse {
	return api.BeginTurnResponse{IsStarted: receipt.IsStarted, Revision: receipt.Revision, ChatID: receipt.ChatID, RunID: receipt.RunID, AnswerID: receipt.AnswerID}
}

func ReadOutput(req api.OutputRequest) archive.Output {
	return archive.Output{ChatID: req.ChatID, RunID: req.RunID, Sequence: req.Sequence, Text: req.Text, Status: req.Status,
		Failure: req.Error, Agent: req.Agent, Model: req.Model}
}

func ReadQuery(req api.ListChatsRequest) archive.Query {
	return archive.Query{Sort: req.Sort, Order: req.Order, Limit: req.Limit, Cursor: req.Cursor}
}

func ReadSelection(req api.GetMessagesRequest) archive.Selection {
	return archive.Selection{ChatID: req.ChatID, MessageID: req.MessageID, BeforeID: req.BeforeID, AfterID: req.AfterID, Limit: req.Limit}
}

func ReadSearch(req api.SearchChatsRequest) archive.Search {
	return archive.Search{Query: req.Query, ChatID: req.ChatID}
}

func WriteHits(hits []archive.Hit) api.SearchChatsResponse {
	rows := make([]api.ChatHit, len(hits))
	for i, hit := range hits {
		rows[i] = api.ChatHit{ChatID: hit.ChatID, MessageID: hit.MessageID, Title: hit.Title, Excerpt: hit.Excerpt}
	}
	return api.SearchChatsResponse{Hits: rows}
}

func writeChat(summary conversation.Summary) api.Chat {
	return api.Chat{SourceRevision: summary.Revision, ChatID: summary.ChatID, Title: summary.Title, CreatedAt: summary.CreatedAt,
		LastMessageAt: summary.LastMessageAt, LastModifiedAt: summary.LastModifiedAt}
}

func WriteList(list archive.List) api.ListChatsResponse {
	chats := make([]api.Chat, len(list.Chats))
	for i, summary := range list.Chats {
		chats[i] = writeChat(summary)
	}
	return api.ListChatsResponse{Chats: chats, Revision: list.Revision, NextCursor: list.NextCursor}
}

func writeMessage(message conversation.Message) api.Message {
	result := api.Message{MessageID: message.ID, RunID: message.RunID, ParentID: message.ParentID, Sequence: message.Sequence,
		IsInterrupted: message.IsInterrupted, Role: api.Role(message.Role), Text: message.Text, Status: api.Status(message.Status),
		Agent: message.Agent, Model: message.Model, Error: message.Failure, At: nil}
	if !message.At.IsZero() {
		result.At = &message.At
	}
	return result
}

func WritePage(page archive.Page) api.GetMessagesResponse {
	messages := make([]api.Message, len(page.Messages))
	for i, message := range page.Messages {
		messages[i] = writeMessage(message)
	}
	return api.GetMessagesResponse{Chat: writeChat(page.Summary), Messages: messages, HasEarlier: page.HasEarlier,
		HasLater: page.HasLater, Revision: page.Revision}
}
