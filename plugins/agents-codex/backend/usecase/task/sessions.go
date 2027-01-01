package task

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// maxSessions is how many conversations the plugin keeps the thread of.
const maxSessions = 64

func getSessionKey(vaultID, conversationID, connectionID, program, model string) string {
	if conversationID == "" {
		return ""
	}
	return strconv.Quote(vaultID) + strconv.Quote(conversationID) + strconv.Quote(connectionID) + strconv.Quote(program) + strconv.Quote(model)
}

// sessions keeps the thread of the program each conversation continues, the most recently recorded ones
// up to maxSessions.
type sessions struct {
	mu     sync.Mutex
	order  []thread
	active map[*context.CancelFunc]string
}

type thread struct {
	key string
	id  string
}

func (s *sessions) begin(ctx context.Context, vaultID string) (context.Context, func()) {
	ctx, cancel := context.WithCancel(ctx)
	s.mu.Lock()
	if s.active == nil {
		s.active = make(map[*context.CancelFunc]string)
	}
	s.active[&cancel] = vaultID
	s.mu.Unlock()
	return ctx, func() {
		cancel()
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.active, &cancel)
	}
}

// ForgetVault cancels active tasks and drops their local thread associations.
func (r *Runner) ForgetVault(ctx context.Context, vaultID string) error {
	s := &r.threads
	s.mu.Lock()
	defer s.mu.Unlock()
	for cancel, id := range s.active {
		if id == vaultID {
			(*cancel)()
		}
	}
	prefix := strconv.Quote(vaultID)
	s.order = slices.DeleteFunc(s.order, func(one thread) bool { return strings.HasPrefix(one.key, prefix) })
	return r.deps.Bindings.ForgetVault(ctx, vaultID)
}

func (s *sessions) get(key string) string {
	// gomutants:disable-next-line BRANCH_IF reason="record rejects an empty key and an absent thread reads as an empty string"
	if key == "" {
		return ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, one := range s.order {
		if one.key == key {
			return one.id
		}
	}
	return ""
}

func (s *sessions) forget(key string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.order = slices.DeleteFunc(s.order, func(one thread) bool { return one.key == key })
}

func (s *sessions) record(ctx context.Context, key, session string) {
	if key == "" || session == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if ctx.Err() != nil {
		return
	}
	s.order = slices.DeleteFunc(s.order, func(one thread) bool { return one.key == key })
	s.order = append(s.order, thread{key: key, id: session})
	for len(s.order) > maxSessions {
		s.order = s.order[1:]
	}
}
