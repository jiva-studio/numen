package testsupport

import (
	"context"
	"slices"
	"strconv"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
)

// Searches answers each query with the state a test sets for it, in one page. A read of a held query waits for its
// release.
type Searches struct {
	mu        sync.Mutex
	functions host.SearchFunctions
	listErr   error
	answers   map[string]host.SearchState
	held      map[string]chan struct{}
	running   map[string]string
	started   []host.SearchStart
	removed   []string
}

func NewSearches() *Searches {
	return &Searches{
		mu: sync.Mutex{}, functions: host.SearchFunctions{}, listErr: nil, answers: map[string]host.SearchState{},
		held: map[string]chan struct{}{}, running: map[string]string{}, started: nil, removed: nil,
	}
}

// SetFunctions sets what ListSearchFunctions returns.
func (s *Searches) SetFunctions(functions host.SearchFunctions, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.functions, s.listErr = functions, err
}

// SetAnswer makes every search of the query end with the state.
func (s *Searches) SetAnswer(query string, state host.SearchState) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.answers[query] = state
}

// HoldSearch keeps the searches of the query running until the returned function is called.
func (s *Searches) HoldSearch(query string) func() {
	s.mu.Lock()
	defer s.mu.Unlock()
	release := make(chan struct{})
	s.held[query] = release
	return sync.OnceFunc(func() { close(release) })
}

// ListStarted returns the searches started, in order.
func (s *Searches) ListStarted() []host.SearchStart {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.started)
}

// ListRemoved returns the ids of the searches removed, in order.
func (s *Searches) ListRemoved() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.removed)
}

// StartSearch returns the ids search-1, search-2 and so on.
func (s *Searches) StartSearch(ctx context.Context, start host.SearchStart) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.started = append(s.started, start)
	id := "search-" + strconv.Itoa(len(s.started))
	s.running[id] = start.Query
	return id, nil
}

func (s *Searches) GetSearch(ctx context.Context, id string, _ host.SearchRead) (host.SearchState, error) {
	if err := ctx.Err(); err != nil {
		return host.SearchState{}, err
	}
	s.mu.Lock()
	query, isThere := s.running[id]
	answer, held := s.answers[query], s.held[query]
	s.mu.Unlock()
	if !isThere {
		return host.SearchState{}, host.ErrSearchNotFound
	}
	if held == nil {
		return answer, nil
	}
	select {
	case <-held:
		return answer, nil
	case <-ctx.Done():
		return host.SearchState{}, ctx.Err()
	}
}

func (s *Searches) DeleteSearch(ctx context.Context, id string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.running, id)
	s.removed = append(s.removed, id)
	return nil
}

func (s *Searches) ListSearchFunctions(ctx context.Context) (host.SearchFunctions, error) {
	if err := ctx.Err(); err != nil {
		return host.SearchFunctions{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.functions, s.listErr
}
