// Package api defines the JSON messages of the history service.
package api

import "time"

const (
	Service            = "md.numen.agents.chat.history"
	MethodBeginTurn    = "BeginTurn"
	MethodAppendOutput = "AppendOutput"
	MethodFinishTurn   = "FinishTurn"
	MethodListChats    = "ListChats"
	MethodSearchChats  = "SearchChats"
	MethodGetMessages  = "GetMessages"
	MethodRenameChat   = "RenameChat"
	MethodDeleteChat   = "DeleteChat"
	MethodWatchChanges = "WatchChanges"
)

type BeginTurnRequest struct {
	VaultID    string `json:"vaultId"`
	ChatID     string `json:"chatId"`
	RunID      string `json:"runId"`
	QuestionID string `json:"questionId"`
	AnswerID   string `json:"answerId"`
	ParentID   string `json:"parentId"`
	Text       string `json:"text"`
	Agent      string `json:"agent"`
	Model      string `json:"model"`
}

type BeginTurnResponse struct {
	IsStarted bool   `json:"isStarted"`
	Revision  uint64 `json:"revision"`
	ChatID    string `json:"chatId"`
	RunID     string `json:"runId"`
	AnswerID  string `json:"answerId"`
}

type OutputRequest struct {
	VaultID  string `json:"vaultId"`
	ChatID   string `json:"chatId"`
	RunID    string `json:"runId"`
	Sequence uint64 `json:"sequence"`
	Text     string `json:"text"`
	Status   string `json:"status"`
	Error    string `json:"error"`
	Agent    string `json:"agent"`
	Model    string `json:"model"`
}

type ListChatsRequest struct {
	VaultID string `json:"vaultId"`
	Sort    string `json:"sort"`
	Order   string `json:"order"`
	Limit   int    `json:"limit"`
	Cursor  string `json:"cursor"`
}

type Chat struct {
	SourceRevision uint64    `json:"sourceRevision"`
	ChatID         string    `json:"chatId"`
	Title          string    `json:"title"`
	CreatedAt      time.Time `json:"createdAt"`
	LastMessageAt  time.Time `json:"lastMessageAt"`
	LastModifiedAt time.Time `json:"lastModifiedAt"`
}

type ListChatsResponse struct {
	Chats      []Chat `json:"chats"`
	Revision   uint64 `json:"revision"`
	NextCursor string `json:"nextCursor"`
}

type SearchChatsRequest struct {
	VaultID string `json:"vaultId"`
	Query   string `json:"query"`
	ChatID  string `json:"chatId,omitempty"`
}

type ChatHit struct {
	ChatID    string `json:"chatId"`
	MessageID string `json:"messageId,omitempty"`
	Title     string `json:"title"`
	Excerpt   string `json:"excerpt"`
}

type SearchChatsResponse struct {
	Hits []ChatHit `json:"hits"`
}

type GetMessagesRequest struct {
	VaultID   string `json:"vaultId"`
	ChatID    string `json:"chatId"`
	MessageID string `json:"messageId"`
	BeforeID  string `json:"beforeId"`
	AfterID   string `json:"afterId"`
	Limit     int    `json:"limit"`
}

type Role string

const (
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
)

type Status string

const (
	StatusPending     Status = "pending"
	StatusCompleted   Status = "completed"
	StatusStopped     Status = "stopped"
	StatusInterrupted Status = "interrupted"
	StatusFailed      Status = "failed"
)

type Message struct {
	MessageID     string     `json:"messageId"`
	RunID         string     `json:"runId"`
	Sequence      uint64     `json:"sequence"`
	IsInterrupted bool       `json:"isInterrupted"`
	ParentID      string     `json:"parentId"`
	Role          Role       `json:"role"`
	Text          string     `json:"text"`
	At            *time.Time `json:"at,omitempty"`
	Status        Status     `json:"status"`
	Agent         string     `json:"agent"`
	Model         string     `json:"model"`
	Error         string     `json:"error"`
}

type GetMessagesResponse struct {
	Chat       Chat      `json:"chat"`
	Messages   []Message `json:"messages"`
	HasEarlier bool      `json:"hasEarlier"`
	HasLater   bool      `json:"hasLater"`
	Revision   uint64    `json:"revision"`
}

type RenameChatRequest struct {
	VaultID string `json:"vaultId"`
	ChatID  string `json:"chatId"`
	Title   string `json:"title"`
}

type DeleteChatRequest struct {
	VaultID string `json:"vaultId"`
	ChatID  string `json:"chatId"`
}

type WatchChangesRequest struct {
	VaultID  string `json:"vaultId"`
	Revision uint64 `json:"revision"`
}

type Change struct {
	Revision uint64 `json:"revision"`
}
