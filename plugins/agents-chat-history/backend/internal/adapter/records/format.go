package records

import (
	"time"

	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/retention"
)

type storedSummary struct {
	Revision       uint64    `json:"revision"`
	ChatID         string    `json:"chatId"`
	Title          string    `json:"title"`
	CreatedAt      time.Time `json:"createdAt"`
	LastMessageAt  time.Time `json:"lastMessageAt"`
	LastModifiedAt time.Time `json:"lastModifiedAt"`
}

type storedReference struct {
	RunID      string `json:"runId"`
	QuestionID string `json:"questionId"`
	AnswerID   string `json:"answerId"`
}

type storedCatalog struct {
	IsClearing bool                  `json:"isClearing,omitempty"`
	Deleting   string                `json:"deleting,omitempty"`
	Revision   uint64                `json:"revision"`
	Chats      map[string]storedChat `json:"chats"`
	Deleted    map[string]bool       `json:"deleted"`
	Waits      map[string]storedWait `json:"waits,omitempty"`
}

type storedWait struct {
	FoundAt time.Time `json:"foundAt"`
	SeenAt  time.Time `json:"seenAt"`
}

type storedChat struct {
	Summary storedSummary     `json:"summary"`
	Turns   []storedReference `json:"turns"`
}

type storedName struct {
	Title   string    `json:"title"`
	GivenAt time.Time `json:"givenAt"`
}

type storedTurn struct {
	ChatID     string          `json:"chatId"`
	Reference  storedReference `json:"reference"`
	ParentID   string          `json:"parentId"`
	Question   string          `json:"question"`
	WrittenAt  time.Time       `json:"writtenAt"`
	Answer     string          `json:"answer"`
	AnsweredAt time.Time       `json:"answeredAt"`
	ModifiedAt time.Time       `json:"modifiedAt"`
	Agent      string          `json:"agent"`
	Model      string          `json:"model"`
	Status     string          `json:"status"`
	Failure    string          `json:"failure"`
	Digest     string          `json:"digest"`
}

func encodeTurn(turn conversation.Turn) storedTurn {
	return storedTurn{
		ChatID:     turn.ChatID,
		Reference:  storedReference(turn.Reference),
		ParentID:   turn.ParentID,
		Question:   turn.Question,
		WrittenAt:  turn.WrittenAt,
		Answer:     turn.Answer,
		AnsweredAt: turn.AnsweredAt,
		ModifiedAt: turn.ModifiedAt,
		Agent:      turn.Agent,
		Model:      turn.Model,
		Status:     turn.Status,
		Failure:    turn.Failure,
		Digest:     turn.FinishDigest,
	}
}

func (turn storedTurn) decode() conversation.Turn {
	return conversation.Turn{
		ChatID:       turn.ChatID,
		Reference:    conversation.Reference(turn.Reference),
		ParentID:     turn.ParentID,
		Question:     turn.Question,
		WrittenAt:    turn.WrittenAt,
		Answer:       turn.Answer,
		AnsweredAt:   turn.AnsweredAt,
		ModifiedAt:   turn.ModifiedAt,
		Agent:        turn.Agent,
		Model:        turn.Model,
		Status:       turn.Status,
		Failure:      turn.Failure,
		FinishDigest: turn.Digest,
	}
}

func encodeCatalog(catalog conversation.Catalog) storedCatalog {
	chats := make(map[string]storedChat, len(catalog.Chats))
	for id, chat := range catalog.Chats {
		refs := make([]storedReference, len(chat.Turns))
		for i, ref := range chat.Turns {
			refs[i] = storedReference(ref)
		}
		chats[id] = storedChat{Summary: storedSummary(chat.Summary), Turns: refs}
	}
	waits := make(map[string]storedWait, len(catalog.Waits))
	for id, wait := range catalog.Waits {
		waits[id] = storedWait(wait)
	}
	return storedCatalog{IsClearing: false, Deleting: "", Revision: catalog.Revision, Chats: chats, Deleted: catalog.Deleted, Waits: waits}
}

func (catalog storedCatalog) decode() conversation.Catalog {
	chats := make(map[string]conversation.Chat, len(catalog.Chats))
	for id, chat := range catalog.Chats {
		refs := make([]conversation.Reference, len(chat.Turns))
		for i, ref := range chat.Turns {
			refs[i] = conversation.Reference(ref)
		}
		chats[id] = conversation.Chat{Summary: conversation.Summary(chat.Summary), Turns: refs}
	}
	waits := make(map[string]retention.Wait, len(catalog.Waits))
	for id, wait := range catalog.Waits {
		waits[id] = retention.Wait(wait)
	}
	return conversation.Catalog{Revision: catalog.Revision, Chats: chats, Deleted: catalog.Deleted, Waits: waits}
}
