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

// keptTranscript holds the turns of a conversation or a pending deletion of a chat or vault.
type keptTranscript struct {
	messages          []conversation.Message
	usedAt            time.Time
	isPendingDeletion bool
}

// history keeps the transcript of each conversation in memory and in the store, where a plugin that was started again
// finds it.
type history struct {
	mu            sync.Mutex
	store         ports.Transcripts
	clock         ports.Clock
	conversations map[conversation.TranscriptKey]*keptTranscript
}

func newHistory(store ports.Transcripts, clock ports.Clock) *history {
	h := &history{mu: sync.Mutex{}, store: store, clock: clock, conversations: map[conversation.TranscriptKey]*keptTranscript{}}
	h.pruneStore(clock.Now())
	return h
}

func (h *history) get(id conversation.TranscriptKey) ([]conversation.Message, error) {
	if id.ChatID == "" {
		return nil, nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if err := h.checkGeneration(id); err != nil {
		return nil, err
	}
	one := h.find(id, h.clock.Now())
	if one == nil {
		return nil, nil
	}
	return append([]conversation.Message(nil), one.messages...), nil
}

func (h *history) append(id conversation.TranscriptKey, transcript []conversation.Message) error {
	if id.ChatID == "" {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if err := h.checkGeneration(id); err != nil {
		return err
	}
	now := h.clock.Now()
	one := h.find(id, now)
	if one == nil {
		one = h.keep(id, nil, now)
	}
	one.messages = trimHistory(append(one.messages, transcript...), historyBudget)
	one.usedAt = now
	h.store.Write(id, one.messages, now)
	h.pruneStore(now)
	return nil
}

func (h *history) find(id conversation.TranscriptKey, now time.Time) *keptTranscript {
	h.forgetIdle(now)
	if one, isKept := h.conversations[id]; isKept {
		return one
	}
	messages, usedAt := h.store.Read(id)
	if len(messages) == 0 || now.Sub(usedAt) >= idleLimit {
		return nil
	}
	return h.keep(id, messages, usedAt)
}

func (h *history) keep(id conversation.TranscriptKey, messages []conversation.Message, usedAt time.Time) *keptTranscript {
	h.limitConversations()
	one := &keptTranscript{messages: messages, usedAt: usedAt, isPendingDeletion: false}
	h.conversations[id] = one
	return one
}

func (h *history) pruneStore(now time.Time) {
	h.store.Prune(now.Add(-idleLimit), maxConversations)
}

func (h *history) forgetIdle(now time.Time) {
	for id, one := range h.conversations {
		if !one.isPendingDeletion && now.Sub(one.usedAt) >= idleLimit {
			delete(h.conversations, id)
		}
	}
}

func (h *history) limitConversations() {
	count := 0
	var oldest conversation.TranscriptKey
	for id, one := range h.conversations {
		if one.isPendingDeletion {
			continue
		}
		count++
		if oldest.ChatID == "" || one.usedAt.Before(h.conversations[oldest].usedAt) {
			oldest = id
		}
	}
	if count >= maxConversations {
		delete(h.conversations, oldest)
	}
}

func trimHistory(kept []conversation.Message, budget int) []conversation.Message {
	size := measureMessages(kept)
	start := 0
	for start < len(kept) && size > budget {
		end := start + 1
		for end < len(kept) && kept[end].Role != userRole {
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
