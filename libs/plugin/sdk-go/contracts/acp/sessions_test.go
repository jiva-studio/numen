package acp

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
)

type cacheFile struct {
	data                []byte
	failRead, failWrite error
	reads, writes       int
}

func (c *cacheFile) ReadCache(context.Context, string) ([]byte, bool, error) {
	c.reads++
	return c.data, c.data != nil, c.failRead
}

func (c *cacheFile) WriteCache(_ context.Context, _ string, data []byte) error {
	c.writes++
	if c.failWrite != nil {
		return c.failWrite
	}
	c.data = bytes.Clone(data)
	return nil
}

func createStore(cache *cacheFile) *SessionStore {
	return NewSessionStore(func(string) SessionCache { return cache })
}

func createRequest(parent, answer string) *TaskRequest {
	return &TaskRequest{VaultId: "vault", Conversation: "chat", Prompt: "private question", SavedTurn: &SavedTurn{ParentId: parent, AnswerId: answer}}
}

func beginTurn(t *testing.T, store *SessionStore, request *TaskRequest) *SessionTurn {
	t.Helper()
	turn, err := store.Begin(t.Context(), request, connection.Call{ConnectionID: "connection"}, "agent", "model")
	if err != nil {
		t.Fatal(err)
	}
	return turn
}

func TestAProviderResumesOnlyTheMatchingSavedParent(t *testing.T) {
	for _, test := range []struct {
		name, chat, parent, connectionID, agent, model, want string
	}{
		{"matching", "chat", "one", "connection", "agent", "model", "session"},
		{"new chat", "another", "one", "connection", "agent", "model", ""},
		{"first turn", "chat", "", "connection", "agent", "model", ""},
		{"earlier branch", "chat", "older", "connection", "agent", "model", ""},
		{"other connection", "chat", "one", "another", "agent", "model", ""},
		{"other agent", "chat", "one", "connection", "another", "model", ""},
		{"other model", "chat", "one", "connection", "agent", "another", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			cache := &cacheFile{}
			first := beginTurn(t, createStore(cache), createRequest("", "one"))
			if err := first.Finish(t.Context(), "session"); err != nil {
				t.Fatal(err)
			}
			if bytes.Contains(cache.data, []byte("private question")) {
				t.Fatal("the cache contains the prompt")
			}
			request := createRequest(test.parent, "two")
			request.Conversation = test.chat
			turn, err := createStore(cache).Begin(t.Context(), request, connection.Call{ConnectionID: test.connectionID}, test.agent, test.model)
			if err != nil || turn.GetSessionID() != test.want {
				t.Fatalf("session ID = %q, error = %v, want %q", turn.GetSessionID(), err, test.want)
			}
		})
	}
}

func TestAnUnsavedTurnDoesNotReachTheCache(t *testing.T) {
	cache := &cacheFile{}
	request := createRequest("", "answer")
	request.SavedTurn = nil
	turn := beginTurn(t, createStore(cache), request)
	if err := turn.Finish(t.Context(), "session"); err != nil {
		t.Fatal(err)
	}
	if cache.reads != 0 || cache.writes != 0 || turn.GetSessionID() != "" {
		t.Fatalf("cache was used for an unsaved question: %d reads and %d writes", cache.reads, cache.writes)
	}
}

func TestOnlyOneTurnCanConsumeABinding(t *testing.T) {
	cache := &cacheFile{}
	store := createStore(cache)
	first := beginTurn(t, store, createRequest("", "one"))
	if err := first.Finish(t.Context(), "session"); err != nil {
		t.Fatal(err)
	}
	second := beginTurn(t, store, createRequest("one", "two"))
	if _, err := store.Begin(t.Context(), createRequest("one", "other"), connection.Call{ConnectionID: "connection"}, "agent", "model"); !connection.IsStop(err) {
		t.Fatalf("concurrent turn = %v, want a stop", err)
	}
	// A process can stop before it reports the outcome of a turn.
	reopened := beginTurn(t, createStore(cache), createRequest("one", "three"))
	if reopened.GetSessionID() != "" {
		t.Fatal("a second process recovered a session already in use")
	}
	if err := store.ForgetVault(t.Context(), "vault"); err != nil {
		t.Fatal(err)
	}
	if err := second.Finish(t.Context(), "session"); err != nil {
		t.Fatal(err)
	}
	if len(cache.data) != 0 {
		t.Fatal("the late result restored the deleted session")
	}
}

func TestFailedCacheWritesCannotGrantASecondTurn(t *testing.T) {
	cache := &cacheFile{}
	store := createStore(cache)
	first := beginTurn(t, store, createRequest("", "one"))
	if err := first.Finish(t.Context(), "session"); err != nil {
		t.Fatal(err)
	}
	cache.failWrite = errors.New("no space")
	turn, err := store.Begin(t.Context(), createRequest("one", "two"), connection.Call{ConnectionID: "connection"}, "agent", "model")
	if turn != nil || !connection.IsStop(err) {
		t.Fatalf("turn = %v, error = %v, want a stop before the session is used", turn, err)
	}
	cache.failWrite = nil
	second := beginTurn(t, store, createRequest("one", "two"))
	cache.failWrite = errors.New("no space")
	if err := second.Finish(t.Context(), "session"); !errors.Is(err, cache.failWrite) {
		t.Fatalf("Finish = %v, want the write error", err)
	}
	cache.failWrite = nil
	if got := beginTurn(t, createStore(cache), createRequest("one", "three")).GetSessionID(); got != "" {
		t.Fatalf("stale ID = %q", got)
	}
}

func TestTheCacheIsBoundedByCountAndSize(t *testing.T) {
	cache := &cacheFile{}
	store := createStore(cache)
	for index := range maxBindings + 1 {
		request := createRequest("", "one")
		request.Conversation = fmt.Sprint(index)
		if err := beginTurn(t, store, request).Finish(t.Context(), "session"); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := readBindings(t.Context(), cache)
	if err != nil || len(entries) != maxBindings || entries[0].Chat != "1" {
		t.Fatalf("cache contains %d entries, error = %v", len(entries), err)
	}
	large := beginTurn(t, store, createRequest("", "another"))
	if err := large.Finish(t.Context(), strings.Repeat("a", maxCacheSize)); !errors.Is(err, errSessionTooLarge) {
		t.Fatalf("oversized session = %v", err)
	}
}

func TestSavedSessionsStayInTheirOwnVault(t *testing.T) {
	vaults := map[string]*cacheFile{"vault": {}, "other": {}}
	store := NewSessionStore(func(id string) SessionCache { return vaults[id] })
	if err := beginTurn(t, store, createRequest("", "one")).Finish(t.Context(), "session"); err != nil {
		t.Fatal(err)
	}
	next := createRequest("one", "two")
	next.VaultId = "other"
	if got := beginTurn(t, store, next).GetSessionID(); got != "" {
		t.Fatalf("session from another vault = %q", got)
	}
	if err := store.ForgetVault(t.Context(), "other"); err != nil {
		t.Fatal(err)
	}
	if got := beginTurn(t, store, createRequest("one", "two")).GetSessionID(); got != "session" {
		t.Fatalf("original session = %q", got)
	}
}

func TestFreshSessionPromptKeepsOnlyWholeTurns(t *testing.T) {
	request := createRequest("one", "two")
	request.History = []*HistoryMessage{
		{Role: HistoryRole_HISTORY_ROLE_PERSON, Text: strings.Repeat("x", 256<<10)},
		{Role: HistoryRole_HISTORY_ROLE_AGENT, Text: "old"},
		{Role: HistoryRole_HISTORY_ROLE_PERSON, Text: "question"},
		{Role: HistoryRole_HISTORY_ROLE_AGENT, Text: "answer"},
	}
	prompt := GetHistoryPrompt(request)
	if !strings.HasSuffix(prompt, "Person: \"question\"\nAgent: \"answer\"\n") || strings.Contains(prompt, "old") {
		t.Fatalf("unexpected history of %d bytes", len(prompt))
	}
	request.SavedTurn = nil
	if GetHistoryPrompt(request) != "" {
		t.Fatal("an unsaved chat supplied a saved history")
	}
}
