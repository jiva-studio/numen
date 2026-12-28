package stacktest

import (
	"context"
	"sync"
	"sync/atomic"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

// Stream is the stream of hints of the server, the network edge of a phone: it counts the streams that are open
// and lets a test send a hint down them.
type Stream struct {
	open  atomic.Int32
	mu    sync.Mutex
	hints []func(domain.VaultID)
}

func (s *Stream) Watch(ctx context.Context, changed func(domain.VaultID)) error {
	s.open.Add(1)
	defer s.open.Add(-1)
	s.mu.Lock()
	s.hints = append(s.hints, changed)
	s.mu.Unlock()
	<-ctx.Done()
	return ctx.Err()
}

func (s *Stream) CountOpen() int { return int(s.open.Load()) }

func (s *Stream) SendHint(id domain.VaultID) {
	s.mu.Lock()
	calls := append([]func(domain.VaultID){}, s.hints...)
	s.mu.Unlock()
	for _, call := range calls {
		call(id)
	}
}
