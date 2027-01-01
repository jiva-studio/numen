package task

import (
	"slices"
	"strconv"
	"strings"
	"sync"
)

// maxSessions is how many conversations the plugin keeps the session of.
const maxSessions = 64

// sessions keeps the session of the program each conversation continues, the most recently recorded
// ones up to maxSessions.
type sessions struct {
	mu    sync.Mutex
	byKey map[string]string
	order []string
}

func (s *sessions) get(key string) string {
	if key == "" {
		return ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.byKey[key]
}

func (s *sessions) set(key, session string) {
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

func (s *sessions) forgetVault(vaultID string) {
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
