// Package sessionstore keeps the session of the program each conversation continues.
package sessionstore

import (
	"slices"
	"strconv"
	"strings"
	"sync"
)

// maxSessions is how many conversations the plugin keeps the session of.
const maxSessions = 64

// Store keeps the session of the program each conversation continues, the most recently recorded
// ones up to maxSessions.
type Store struct {
	mu    sync.Mutex
	byKey map[string]string
	order []string
}

func (s *Store) Get(key string) string {
	if key == "" {
		return ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.byKey[key]
}

func (s *Store) Set(key, session string) {
	if key == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.byKey == nil {
		s.byKey = map[string]string{}
	}
	s.order = slices.DeleteFunc(s.order, func(one string) bool { return one == key })
	if session == "" {
		delete(s.byKey, key)
		return
	}
	s.order = append(s.order, key)
	s.byKey[key] = session
	for len(s.order) > maxSessions {
		delete(s.byKey, s.order[0])
		s.order = s.order[1:]
	}
}

// New returns an empty store.
func New() *Store { return &Store{mu: sync.Mutex{}, byKey: nil, order: nil} }

func (s *Store) ForgetVault(vaultID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	prefix := strconv.Quote(vaultID)
	s.order = slices.DeleteFunc(s.order, func(key string) bool {
		if !strings.HasPrefix(key, prefix) {
			return false
		}
		delete(s.byKey, key)
		return true
	})
}
