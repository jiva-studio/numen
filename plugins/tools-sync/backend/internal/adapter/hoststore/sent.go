package hoststore

import "github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"

// sentBytes is what the pass over a vault has to send of its files and what it has sent of them.
type sentBytes struct {
	sent    int64
	pending int64
}

// AddPendingBytes adds bytes the pass over the vault has to send.
func (s *Links) AddPendingBytes(id domain.VaultID, n int64) {
	s.state.changeSentBytes(id, func(count *sentBytes) { count.pending += n })
}

// AddSentBytes adds bytes the pass over the vault has sent.
func (s *Links) AddSentBytes(id domain.VaultID, n int64) {
	s.state.changeSentBytes(id, func(count *sentBytes) { count.sent += n })
}

// GetSentBytes returns the bytes the pass over the vault has sent, at most those it has to send, and those it has to
// send.
func (s *Links) GetSentBytes(id domain.VaultID) (sent, pending int64) {
	s.state.sending.Lock()
	defer s.state.sending.Unlock()
	count := s.state.sent[id]
	return min(count.sent, count.pending), count.pending
}

// ClearSentBytes forgets the bytes of the pass over the vault.
func (s *Links) ClearSentBytes(id domain.VaultID) {
	s.state.sending.Lock()
	defer s.state.sending.Unlock()
	delete(s.state.sent, id)
}

func (s *stores) changeSentBytes(id domain.VaultID, change func(*sentBytes)) {
	s.sending.Lock()
	defer s.sending.Unlock()
	count := s.sent[id]
	change(&count)
	s.sent[id] = count
}
