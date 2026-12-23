package answer

import (
	"log/slog"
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

// history keeps the transcript of each conversation in memory and in the store, where a plugin that was started again
// finds it. A store that fails is logged, and the conversation continues from memory.
type history struct {
	mu            sync.Mutex
	store         ports.Transcripts
	clock         ports.Clock
	conversations map[string]*keptTranscript
}

func newHistory(store ports.Transcripts, clock ports.Clock) *history {
	h := &history{mu: sync.Mutex{}, store: store, clock: clock, conversations: map[string]*keptTranscript{}}
	h.pruneStore(clock.Now())
	return h
}

func (h *history) get(id string) []conversation.Message {
	if id == "" {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	one := h.find(id, h.clock.Now())
	if one == nil {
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
	one := h.find(id, now)
	if one == nil {
		one = h.keep(id, nil, now)
	}
	one.messages = trimHistory(append(one.messages, transcript...), historyBudget)
	one.usedAt = now
	if err := h.store.Write(id, one.messages, now); err != nil {
		slog.Warn("keep the conversation for the next start", "error", err)
	}
	h.pruneStore(now)
}

func (h *history) find(id string, now time.Time) *keptTranscript {
	h.forgetIdle(now)
	if one, isKept := h.conversations[id]; isKept {
		return one
	}
	messages, usedAt, err := h.store.Read(id)
	if err != nil {
		slog.Warn("read the conversation of an earlier start", "error", err)
		return nil
	}
	if len(messages) == 0 || now.Sub(usedAt) >= idleLimit {
		return nil
	}
	return h.keep(id, messages, usedAt)
}

func (h *history) keep(id string, messages []conversation.Message, usedAt time.Time) *keptTranscript {
	if len(h.conversations) >= maxConversations {
		h.forgetOldest()
	}
	one := &keptTranscript{messages: messages, usedAt: usedAt}
	h.conversations[id] = one
	return one
}

func (h *history) pruneStore(now time.Time) {
	if err := h.store.Prune(now.Add(-idleLimit), maxConversations); err != nil {
		slog.Warn("delete the conversations that ended", "error", err)
	}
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
