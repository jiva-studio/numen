package records

import (
	"encoding/json"
	"time"

	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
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

type operation struct {
	ChatID    string           `json:"chatId"`
	Position  int              `json:"position"`
	Reference *storedReference `json:"reference,omitempty"`
}

type storedCatalog struct {
	IsClearing bool                  `json:"isClearing,omitempty"`
	Operation  *operation            `json:"operation,omitempty"`
	Revision   uint64                `json:"revision"`
	Chats      map[string]storedChat `json:"chats"`
	Deleted    map[string]bool       `json:"deleted"`
}

type storedChat struct {
	Summary storedSummary     `json:"summary"`
	Turns   []storedReference `json:"turns"`
}

type storedTurn struct {
	Summary      json.RawMessage `json:"summary"`
	Reference    json.RawMessage `json:"reference"`
	ParentID     string          `json:"parentId"`
	Question     string          `json:"question"`
	WrittenAt    time.Time       `json:"writtenAt"`
	Answer       string          `json:"answer"`
	AnsweredAt   time.Time       `json:"answeredAt"`
	Agent        string          `json:"agent"`
	Model        string          `json:"model"`
	Status       string          `json:"status"`
	Failure      string          `json:"failure"`
	Sequence     uint64          `json:"sequence"`
	FinishDigest string          `json:"finishDigest"`
}

func encodeTurn(turn conversation.Turn) (storedTurn, error) {
	summary, err := json.Marshal(storedSummary(turn.Summary))
	if err != nil {
		return storedTurn{}, err
	}
	reference, err := json.Marshal(storedReference(turn.Reference))
	if err != nil {
		return storedTurn{}, err
	}
	return storedTurn{
		Summary:      summary,
		Reference:    reference,
		ParentID:     turn.ParentID,
		Question:     turn.Question,
		WrittenAt:    turn.WrittenAt,
		Answer:       turn.Answer,
		AnsweredAt:   turn.AnsweredAt,
		Agent:        turn.Agent,
		Model:        turn.Model,
		Status:       turn.Status,
		Failure:      turn.Failure,
		Sequence:     turn.Sequence,
		FinishDigest: turn.FinishDigest,
	}, nil
}

func (turn storedTurn) decode() (conversation.Turn, error) {
	var summary storedSummary
	var reference storedReference
	if json.Unmarshal(turn.Summary, &summary) != nil || json.Unmarshal(turn.Reference, &reference) != nil {
		return conversation.Turn{}, conversation.ErrCorrupt
	}
	return conversation.Turn{
		Summary:      conversation.Summary(summary),
		Reference:    conversation.Reference(reference),
		ParentID:     turn.ParentID,
		Question:     turn.Question,
		WrittenAt:    turn.WrittenAt,
		Answer:       turn.Answer,
		AnsweredAt:   turn.AnsweredAt,
		Agent:        turn.Agent,
		Model:        turn.Model,
		Status:       turn.Status,
		Failure:      turn.Failure,
		Sequence:     turn.Sequence,
		FinishDigest: turn.FinishDigest,
	}, nil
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
	return storedCatalog{IsClearing: false, Operation: nil, Revision: catalog.Revision, Chats: chats, Deleted: catalog.Deleted}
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
	return conversation.Catalog{Revision: catalog.Revision, Chats: chats, Deleted: catalog.Deleted}
}
