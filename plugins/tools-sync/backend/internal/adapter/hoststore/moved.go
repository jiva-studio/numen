package hoststore

import "github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"

// movedBytes is what the pass over a vault has to move of its files, in both directions, and what it has moved of them.
type movedBytes struct {
	moved   int64
	pending int64
}

// AddPendingBytes adds bytes the pass over the vault has to send or bring down.
func (s *Links) AddPendingBytes(id domain.VaultID, n int64) {
	s.state.changeMovedBytes(id, func(count *movedBytes) { count.pending += n })
}

// AddMovedBytes adds bytes the pass over the vault has sent or brought down.
func (s *Links) AddMovedBytes(id domain.VaultID, n int64) {
	s.state.changeMovedBytes(id, func(count *movedBytes) { count.moved += n })
}

// GetMovedBytes returns the bytes the pass over the vault has moved, at most those it has to move, and those it has to
// move.
func (s *Links) GetMovedBytes(id domain.VaultID) (moved, pending int64) {
	s.state.moving.Lock()
	defer s.state.moving.Unlock()
	count := s.state.moved[id]
	return min(count.moved, count.pending), count.pending
}

func (s *stores) clearMovedBytes(id domain.VaultID) {
	s.moving.Lock()
	defer s.moving.Unlock()
	delete(s.moved, id)
}

func (s *stores) changeMovedBytes(id domain.VaultID, change func(*movedBytes)) {
	s.moving.Lock()
	defer s.moving.Unlock()
	count := s.moved[id]
	change(&count)
	s.moved[id] = count
}
