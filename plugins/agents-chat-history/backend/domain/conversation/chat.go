// Package conversation defines the visible history of a chat.
package conversation

import (
	"errors"
	"strings"
	"time"

	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/retention"
)

var (
	ErrInvalid  = errors.New("invalid chat request")
	ErrMissing  = errors.New("chat or message not found")
	ErrConflict = errors.New("chat changed")
	ErrCorrupt  = errors.New("invalid chat archive")
)

// Summary is the metadata a list reads without loading the transcript.
type Summary struct {
	Revision       uint64
	ChatID         string
	Title          string
	CreatedAt      time.Time
	LastMessageAt  time.Time
	LastModifiedAt time.Time
}

// Reference identifies the two messages of a run, in their order in the chat.
type Reference struct {
	RunID      string
	QuestionID string
	AnswerID   string
}

// HasMessage reports whether the run reserved this message identity.
func (r Reference) HasMessage(id string) bool {
	return r.QuestionID == id || r.AnswerID == id
}

// Chat holds the metadata and the turns in the order they were asked.
type Chat struct {
	Summary Summary
	Turns   []Reference
}

// Catalog is the current revision of one vault. Deleted has the chats that were removed, also one that returned with
// the files of another device: it lost turns that were published. Waits has the expired chats that are not deleted yet.
type Catalog struct {
	Revision uint64
	Chats    map[string]Chat
	Deleted  map[string]bool
	Waits    map[string]retention.Wait
}

// Turn is the durable record of a question and the answer reserved for it.
type Turn struct {
	ChatID       string
	Reference    Reference
	ParentID     string
	Question     string
	WrittenAt    time.Time
	Answer       string
	AnsweredAt   time.Time
	ModifiedAt   time.Time
	Agent        string
	Model        string
	Status       string
	Failure      string
	FinishDigest string
}

// GetSequence returns the number of the last output of the run. A run has one output, which finishes it.
func (t Turn) GetSequence() uint64 {
	if t.Status == Pending {
		return 0
	}
	return 1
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
