package transcriptfile

import (
	"sync"

	"github.com/jiva-studio/numen/plugins/agents-numen/backend/conversation"
)

// memoryMarkers tracks invalidations for the lifetime of a plugin without a data directory.
type memoryMarkers struct {
	mu          sync.Mutex
	generations map[string]uint64
	deleted     map[conversation.TranscriptKey]struct{}
}

func newMemoryMarkers() *memoryMarkers {
	return &memoryMarkers{
		mu:          sync.Mutex{},
		generations: make(map[string]uint64),
		deleted:     make(map[conversation.TranscriptKey]struct{}),
	}
}

func (m *memoryMarkers) getGeneration(key conversation.TranscriptKey) (uint64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key.Generation = 0
	if _, exists := m.deleted[key]; exists {
		return 0, conversation.ErrForgotten
	}
	return m.generations[key.VaultID], nil
}

func (m *memoryMarkers) forget(key conversation.TranscriptKey) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if key.ChatID != "" {
		key.Generation = 0
		m.deleted[key] = struct{}{}
		return nil
	}
	next, err := incrementGeneration(m.generations[key.VaultID])
	if err != nil {
		return err
	}
	m.generations[key.VaultID] = next
	return nil
}
