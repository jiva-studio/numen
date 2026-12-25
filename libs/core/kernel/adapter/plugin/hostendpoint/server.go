package hostendpoint

import (
	"context"
	"sync"
)

// Server opens the Endpoint on the first call to Open that finds something to serve, and closes it.
type Server struct {
	open func(context.Context) (*Endpoint, error)
	lent *Services

	mu       sync.Mutex
	endpoint endpoint
}

// NewServer creates a server that serves callers and accounts on address once Open finds a service set.
func NewServer(address string, callers Callers, accounts AccountCalls) *Server {
	open := func(ctx context.Context) (*Endpoint, error) {
		if !hasServices(callers.Lent, accounts) {
			return nil, nil
		}
		return Open(ctx, address, callers, accounts)
	}
	return &Server{open: open, lent: callers.Lent}
}

// Open starts serving when the host lends the completer, the vault, the search, the queue of work, the
// dependencies or the identity of this device, and returns the port. It returns port 0 while the host
// lends none of them, and the port it already serves on when it is open.
func (s *Server) Open(ctx context.Context) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.endpoint != nil {
		return s.endpoint.GetPort(), nil
	}
	endpoint, err := s.open(ctx)
	if err != nil || endpoint == nil {
		return 0, err
	}
	s.endpoint = endpoint
	return endpoint.GetPort(), nil
}

func hasServices(lent *Services, accounts AccountCalls) bool {
	return lent.GetModelCalls() != nil || lent.GetPluginVault() != nil ||
		lent.GetPluginWork() != nil ||
		lent.GetPluginSearch() != nil || accounts.isServed()
}

// GetPort returns the port the server serves on, or 0 while it is not open.
func (s *Server) GetPort() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.endpoint == nil {
		return 0
	}
	return s.endpoint.GetPort()
}

// Close stops serving and waits for the calls being served to end, up to ctx.
func (s *Server) Close(ctx context.Context) error {
	s.mu.Lock()
	endpoint := s.endpoint
	s.endpoint = nil
	s.mu.Unlock()
	if endpoint == nil {
		return nil
	}
	return endpoint.Close(ctx)
}

// ClearPlugin forgets the tasks, the turns and the vault holds of a plugin whose process has ended.
func (s *Server) ClearPlugin(pluginID string) {
	s.mu.Lock()
	endpoint := s.endpoint
	s.mu.Unlock()
	if endpoint != nil {
		endpoint.ClearPluginTasks(pluginID)
	}
	if work := s.lent.GetPluginWork(); work != nil {
		work.ClearPlugin(pluginID)
	}
	if pluginVault := s.lent.GetPluginVault(); pluginVault != nil && pluginVault.Locks != nil {
		pluginVault.Locks.ReleaseOwner(pluginID)
	}
}

// endpoint is an endpoint that answers the calls of plugins.
type endpoint interface {
	GetPort() int
	Close(ctx context.Context) error
	ClearPluginTasks(pluginID string)
}
