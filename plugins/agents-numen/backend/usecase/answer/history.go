package answer

import (
	"sync"
	"time"

	"github.com/jiva-studio/numen/plugins/agents-numen/backend/conversation"
	"github.com/jiva-studio/numen/plugins/agents-numen/backend/ports"
)

const (
	// maxConversations is how many conversations the history keeps; a new one forgets the one used longest ago.
	maxConversations = 8
	// idleLimit is how long a conversation is kept after its last turn.
	idleLimit = 30 * time.Minute
	// historyBudget is how many bytes of a request the system message, the kept turns and the question may
	// take together, about 64k tokens at 4 bytes a token: a connection of llm.chat does not tell the
	// context window of its models.
	historyBudget = 256 * 1024
)

// keptTranscript is the transcript of one conversation and when its last turn ended.
type keptTranscript struct {
	messages []conversation.Message
	usedAt   time.Time
}

// history keeps the transcript of each conversation.
type history struct {
	mu            sync.Mutex
	clock         ports.Clock
	conversations map[string]*keptTranscript
}

func newHistory(clock ports.Clock) *history {
	return &history{mu: sync.Mutex{}, clock: clock, conversations: map[string]*keptTranscript{}}
}

func (h *history) get(id string) []conversation.Message {
	if id == "" {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.forgetIdle(h.clock.Now())
	one, isKept := h.conversations[id]
	if !isKept {
		return nil
	}
	return append([]conversation.Message(nil), one.messages...)
}

func (h *history) append(id string, transcript []conversation.Message) {
	if id == "" {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	now := h.clock.Now()
	h.forgetIdle(now)
	one, isKept := h.conversations[id]
	if !isKept {
		if len(h.conversations) >= maxConversations {
			h.forgetOldest()
		}
		one = &keptTranscript{messages: nil, usedAt: now}
		h.conversations[id] = one
	}
	one.messages = append(one.messages, transcript...)
	one.usedAt = now
}

func (h *history) forgetIdle(now time.Time) {
	for id, one := range h.conversations {
		if now.Sub(one.usedAt) >= idleLimit {
			delete(h.conversations, id)
		}
	}
}

func (h *history) forgetOldest() {
	oldest := ""
	for id, one := range h.conversations {
		if oldest == "" || one.usedAt.Before(h.conversations[oldest].usedAt) {
			oldest = id
		}
	}
	delete(h.conversations, oldest)
}

func trimHistory(kept []conversation.Message, budget int) []conversation.Message {
	size := measureMessages(kept)
	start := 0
	for start < len(kept) && size > budget {
		end := start + 1
		for end < len(kept) && kept[end].Role != "user" {
			end++
		}
		size -= measureMessages(kept[start:end])
		start = end
	}
	return kept[start:]
}

func measureMessages(messages []conversation.Message) int {
	size := 0
	for _, message := range messages {
		size += len(message.Role) + len(message.Text) + len(message.ToolCallID)
		for _, call := range message.ToolCalls {
			size += len(call.ID) + len(call.Name) + len(call.Arguments)
		}
	}
	return size
}
