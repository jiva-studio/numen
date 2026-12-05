// Package textskips keeps the sources whose text indexing a person canceled.
package textskips

import "sync"

// Skips is the sources whose text indexing a person canceled, until they change. It is held in memory
// only, so a restart indexes them again. It is safe to use from several goroutines.
type Skips struct {
	mu    sync.Mutex
	paths map[string]bool
}

// New returns skips that leave nothing out.
func New() *Skips {
	return &Skips{paths: map[string]bool{}}
}

// Add skips the source at the path until it changes.
func (s *Skips) Add(path string) {
	if path == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.paths[path] = true
}

// IsSkipped reports whether the text of the source at the path is skipped.
func (s *Skips) IsSkipped(path string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.paths[path]
}

// Clear stops skipping the sources at the paths.
func (s *Skips) Clear(paths []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, path := range paths {
		delete(s.paths, path)
	}
}
