// Package vectorskips keeps the sources whose embedding a person canceled.
package vectorskips

import "sync"

// Skips is the sources whose embedding a person canceled, with the number of chunks they hold. It
// is held in memory only, so a restart embeds them again.
//
// A source is skipped while its content hash is the one the pass first saw after the cancel. A change the
// vault reports for its path clears it. It is safe to use from several goroutines.
type Skips struct {
	mu         sync.Mutex
	seen       map[string]*string
	chunks     int64
	generation uint64
}

// New returns skips that leave nothing out.
func New() *Skips {
	return &Skips{seen: map[string]*string{}}
}

// Add skips the source at the path until its content changes.
func (s *Skips) Add(path string) {
	if path == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seen[path] = nil
	s.forgetChunks()
}

// IsSkipped reports whether the source at the path is skipped for the content with the hash. The first
// call after the cancel records the hash.
func (s *Skips) IsSkipped(path, hash string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	seen, isListed := s.seen[path]
	switch {
	case !isListed:
		return false
	case seen == nil:
		s.seen[path] = &hash
		return true
	case *seen == hash:
		return true
	default:
		delete(s.seen, path)
		s.forgetChunks()
		return false
	}
}

// Clear stops skipping the sources at the paths.
func (s *Skips) Clear(paths []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, path := range paths {
		delete(s.seen, path)
	}
	s.forgetChunks()
}

// ReadChunks returns how many chunks the skipped sources hold, and the generation of the skipped set that
// number belongs to.
func (s *Skips) ReadChunks() (chunks int64, generation uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.chunks, s.generation
}

// SetChunks records how many chunks the skipped sources hold, unless the set changed since the generation.
func (s *Skips) SetChunks(n int, generation uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if generation == s.generation {
		s.chunks = int64(n)
	}
}

func (s *Skips) forgetChunks() {
	s.chunks = 0
	s.generation++
}
