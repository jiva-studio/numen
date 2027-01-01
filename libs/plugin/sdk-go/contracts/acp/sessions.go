package acp

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
)

var errSessionTooLarge = errors.New("the saved session exceeds the cache limit")

const (
	sessionCache = "acp-sessions"
	maxBindings  = 64
	maxCacheSize = 256 << 10
)

// SessionCache is the local cache of one plugin in one vault.
type SessionCache interface {
	ReadCache(ctx context.Context, name string) ([]byte, bool, error)
	WriteCache(ctx context.Context, name string, content []byte) error
}

// SessionStore associates a provider's sessions with the last completed answer of each saved chat.
// The host gives each plugin a private cache per vault on this installation.
type SessionStore struct {
	cache  func(string) SessionCache
	mu     sync.Mutex
	active map[chatKey]*SessionTurn
}

type chatKey struct {
	vault, chat string
}

type binding struct {
	Chat       string `json:"chat"`
	Answer     string `json:"answer"`
	Connection string `json:"connection"`
	Agent      string `json:"agent"`
	Model      string `json:"model"`
	Session    string `json:"session"`
}

// SessionTurn holds the exclusive use of a saved chat for one turn.
type SessionTurn struct {
	store *SessionStore
	key   chatKey
	next  binding
	id    string
}

// NewSessionStore creates a store using the plugin's own cache for each named vault.
func NewSessionStore(cache func(vaultID string) SessionCache) *SessionStore {
	return &SessionStore{cache: cache, mu: sync.Mutex{}, active: make(map[chatKey]*SessionTurn)}
}

// Begin takes the previous binding out of the cache before the provider can advance its session.
func (s *SessionStore) Begin(ctx context.Context, request *TaskRequest, call connection.Call, agent, model string) (*SessionTurn, error) {
	saved := request.GetSavedTurn()
	key := chatKey{vault: request.GetVaultId(), chat: request.GetConversation()}
	if s == nil || s.cache == nil || !canSave(key, saved, call, agent) {
		return nil, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.active[key] != nil {
		return nil, connection.NewStopError(connection.ReasonUnavailable)
	}
	next := binding{Chat: key.chat, Answer: saved.GetAnswerId(), Connection: call.ConnectionID, Agent: agent, Model: model, Session: ""}
	turn := &SessionTurn{store: s, key: key, next: next, id: ""}
	cache := s.cache(key.vault)
	entries, err := readBindings(ctx, cache)
	if err != nil {
		return nil, connection.NewStopError(connection.ReasonUnavailable)
	}
	for i, previous := range entries {
		if previous.Chat != key.chat {
			continue
		}
		if err := writeBindings(ctx, cache, slices.Delete(entries, i, i+1)); err != nil {
			return nil, connection.NewStopError(connection.ReasonUnavailable)
		}
		if previous.isMatch(saved.GetParentId(), next) {
			turn.id = previous.Session
		}
		break
	}
	s.active[key] = turn
	return turn, nil
}

func canSave(key chatKey, saved *SavedTurn, call connection.Call, agent string) bool {
	return key.vault != "" && key.chat != "" && call.ConnectionID != "" && agent != "" &&
		saved.GetAnswerId() != "" && saved.GetAnswerId() != saved.GetParentId()
}

func (b binding) isMatch(parentID string, next binding) bool {
	return parentID != "" && b.Answer == parentID && b.Connection == next.Connection &&
		b.Agent == next.Agent && b.Model == next.Model
}

// GetSessionID returns the provider's session for the named parent, or an empty string for a fresh session.
func (t *SessionTurn) GetSessionID() string {
	if t == nil {
		return ""
	}
	return t.id
}

// Finish releases the turn. An empty ID leaves the chat without a binding.
func (t *SessionTurn) Finish(ctx context.Context, sessionID string) error {
	if t == nil {
		return nil
	}
	s := t.store
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.active[t.key] != t {
		return nil
	}
	delete(s.active, t.key)
	if sessionID == "" || ctx.Err() != nil {
		return nil
	}
	cache := s.cache(t.key.vault)
	entries, err := readBindings(ctx, cache)
	if err != nil {
		return err
	}
	next := t.next
	next.Session = sessionID
	entries = append(entries, next)
	if len(entries) > maxBindings {
		entries = entries[len(entries)-maxBindings:]
	}
	return writeBindings(ctx, cache, entries)
}

// ForgetVault revokes the turns in progress and removes all bindings of the vault.
func (s *SessionStore) ForgetVault(ctx context.Context, vaultID string) error {
	if s == nil || s.cache == nil || vaultID == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for key := range s.active {
		if key.vault == vaultID {
			delete(s.active, key)
		}
	}
	return s.cache(vaultID).WriteCache(ctx, sessionCache, nil)
}

func readBindings(ctx context.Context, cache SessionCache) ([]binding, error) {
	raw, found, err := cache.ReadCache(ctx, sessionCache)
	if err != nil || !found || len(raw) == 0 || len(raw) > maxCacheSize {
		return nil, err
	}
	var entries []binding
	if json.Unmarshal(raw, &entries) == nil && len(entries) <= maxBindings {
		return entries, nil
	}
	return nil, nil
}

func writeBindings(ctx context.Context, cache SessionCache, entries []binding) error {
	data, err := json.Marshal(entries)
	if err != nil {
		return err
	}
	if len(data) > maxCacheSize {
		return errSessionTooLarge
	}
	return cache.WriteCache(ctx, sessionCache, data)
}
