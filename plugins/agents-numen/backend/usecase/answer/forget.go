package answer

import (
	"errors"
	"time"

	"github.com/jiva-studio/numen/plugins/agents-numen/backend/conversation"
)

// Forget cancels tasks and clears the context of a conversation. An empty chat ID clears the vault.
func (a *Answerer) Forget(vaultID, chatID string) error {
	if vaultID == "" {
		return errors.New("a vault is required to forget a conversation")
	}
	target := conversation.TranscriptKey{VaultID: vaultID, ChatID: chatID, Generation: 0}
	a.history.mu.Lock()
	defer a.history.mu.Unlock()
	a.running.cancelTasks(target)
	for key := range a.history.conversations {
		if key.IsDeletedBy(target) {
			delete(a.history.conversations, key)
		}
	}
	a.history.conversations[target] = &keptTranscript{messages: nil, usedAt: time.Time{}, isPendingDeletion: true}
	if err := a.history.store.Forget(target); err != nil {
		return err
	}
	delete(a.history.conversations, target)
	return nil
}

func (r *runningTasks) cancelTasks(target conversation.TranscriptKey) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for cancel, key := range r.cancels {
		if key.IsDeletedBy(target) {
			(*cancel)()
		}
	}
}

func (h *history) getKey(key conversation.TranscriptKey) (conversation.TranscriptKey, error) {
	if key.VaultID == "" || key.ChatID == "" {
		return key, nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.hasPendingDeletion(key) {
		return conversation.TranscriptKey{}, conversation.ErrForgotten
	}
	generation, err := h.store.GetGeneration(key)
	key.Generation = generation
	return key, err
}

func (h *history) checkGeneration(key conversation.TranscriptKey) error {
	if key.VaultID == "" {
		return nil
	}
	if h.hasPendingDeletion(key) {
		return conversation.ErrForgotten
	}
	generation, err := h.store.GetGeneration(key)
	if err != nil {
		return err
	}
	if generation != key.Generation {
		return conversation.ErrForgotten
	}
	return nil
}

func (h *history) hasPendingDeletion(key conversation.TranscriptKey) bool {
	for target, one := range h.conversations {
		if one.isPendingDeletion && key.IsDeletedBy(target) {
			return true
		}
	}
	return false
}
