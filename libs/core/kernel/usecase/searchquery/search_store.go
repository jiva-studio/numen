package searchquery

import (
	"sync"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchrun"
)

type storedSearch struct {
	record  searchrun.Record
	stopped chan struct{}
}

// Store keeps the searches in memory by id, each with a channel closed when it stops running. It is safe to
// use from several goroutines.
type Store struct {
	mu      sync.Mutex
	entries map[searchrun.ID]*storedSearch
}

// NewStore returns an empty store.
func NewStore() *Store {
	return &Store{entries: map[searchrun.ID]*storedSearch{}}
}

// AddSearch stores a new record and returns the channel closed when the search stops running.
func (s *Store) AddSearch(r searchrun.Record) <-chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	e := &storedSearch{record: r, stopped: make(chan struct{})}
	if !r.IsRunning {
		close(e.stopped)
	}
	s.entries[r.ID] = e
	return e.stopped
}

// FindSearch returns the record and its stop channel.
func (s *Store) FindSearch(id searchrun.ID) (searchrun.Record, <-chan struct{}, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, isFound := s.entries[id]
	if !isFound {
		return searchrun.Record{}, nil, false
	}
	return e.record, e.stopped, true
}

// ChangeSearch applies change to the record under the lock of the store and closes the stop channel
// when change ends the run. It returns false when the store has no record with the id.
func (s *Store) ChangeSearch(id searchrun.ID, change func(*searchrun.Record)) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, isFound := s.entries[id]
	if !isFound {
		return false
	}
	wasRunning := e.record.IsRunning
	change(&e.record)
	if wasRunning && !e.record.IsRunning {
		close(e.stopped)
	}
	return true
}

// RemoveSearches ignores an id the store does not hold, and leaves the stop channel of a running search open.
func (s *Store) RemoveSearches(ids []searchrun.ID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, id := range ids {
		delete(s.entries, id)
	}
}

// ListSearches returns the records of every search, in no order.
func (s *Store) ListSearches() []searchrun.Record {
	s.mu.Lock()
	defer s.mu.Unlock()
	records := make([]searchrun.Record, 0, len(s.entries))
	for _, e := range s.entries {
		records = append(records, e.record)
	}
	return records
}
