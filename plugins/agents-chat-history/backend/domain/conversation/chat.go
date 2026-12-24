// Package conversation defines the visible history of a chat.
package conversation

import (
	"errors"
	"strings"
	"time"
)

var (
	ErrInvalid  = errors.New("invalid chat request")
	ErrMissing  = errors.New("chat or message not found")
	ErrConflict = errors.New("chat changed")
	ErrCorrupt  = errors.New("invalid chat archive")
)

// Summary is the metadata a list reads without loading the transcript.
type Summary struct {
	Revision       uint64    `json:"revision"`
	ChatID         string    `json:"chatId"`
	Title          string    `json:"title"`
	CreatedAt      time.Time `json:"createdAt"`
	LastMessageAt  time.Time `json:"lastMessageAt"`
	LastModifiedAt time.Time `json:"lastModifiedAt"`
}

// Reference identifies the two messages of a run, in their order in the chat.
type Reference struct {
	RunID      string `json:"runId"`
	QuestionID string `json:"questionId"`
	AnswerID   string `json:"answerId"`
}

// HasMessage reports whether the run reserved this message identity.
func (r Reference) HasMessage(id string) bool {
	return r.QuestionID == id || r.AnswerID == id
}

// Chat holds the metadata and the positions of the turns.
type Chat struct {
	Summary Summary     `json:"summary"`
	Turns   []Reference `json:"turns"`
}

// Catalogue is the current revision of one vault.
type Catalogue struct {
	Revision uint64          `json:"revision"`
	Chats    map[string]Chat `json:"chats"`
	Deleted  map[string]bool `json:"deleted"`
}

// Turn is the durable record of a question and the answer reserved for it.
type Turn struct {
	Summary    Summary   `json:"summary"`
	Reference  Reference `json:"reference"`
	ParentID   string    `json:"parentId"`
	Question   string    `json:"question"`
	WrittenAt  time.Time `json:"writtenAt"`
	Answer     string    `json:"answer"`
	AnsweredAt time.Time `json:"answeredAt"`
	Agent      string    `json:"agent"`
	Model      string    `json:"model"`
	Status     string    `json:"status"`
	Failure    string    `json:"failure"`
	Sequence   uint64    `json:"sequence"`
	LastChunk  string    `json:"lastChunk"`
	Parts      int       `json:"parts"`
}

const (
	Pending     = "pending"
	Completed   = "completed"
	Stopped     = "stopped"
	Interrupted = "interrupted"
	Failed      = "failed"
)

// Message is a visible question or answer.
type Message struct {
	ID            string
	RunID         string
	Sequence      uint64
	IsInterrupted bool
	ParentID      string
	Role          string
	Text          string
	At            time.Time
	Status        string
	Agent         string
	Model         string
	Failure       string
}

// GetTitle returns the first non-empty line of a question.
func GetTitle(question string) string {
	for line := range strings.SplitSeq(question, "\n") {
		if title := strings.TrimSpace(line); title != "" {
			return title
		}
	}
	return ""
}

// IsID reports whether id is a canonical UUID.
func IsID(id string) bool {
	if len(id) != 36 {
		return false
	}
	for i, c := range id {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if c != '-' {
				return false
			}
			continue
		}
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}
