package hostendpoint

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"testing"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/chunking"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	sourcedomain "github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/transport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/indexfile"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/pluginindex"
)

const chatQuestion = "Where do herons nest?"

// publishedChats is the chat collection of one plugin over the index of the installation.
type publishedChats struct {
	sources *pluginindex.PluginSources
	search  *recordingSearch
	client  numenv1connect.SearchServiceClient
}

func newPublishedChats(t *testing.T) publishedChats {
	t.Helper()
	db, err := index.Open(t.Context(), indexfile.GetPath(t), index.DisableSync())
	if err != nil {
		t.Fatal(err)
	}
	testsupport.CloseAfter(t, db)
	if err := db.Vaults().Repository().Register(t.Context(), "v1"); err != nil {
		t.Fatal(err)
	}
	read := func(context.Context, domain.Vault, sourcedomain.PluginKey, uint64, string) (sourcedomain.PluginText, error) {
		return sourcedomain.PluginText{Text: chatQuestion, RunID: "run"}, nil
	}
	sources := pluginindex.NewPluginSources(db.Chunks().Sources(), read, testsupport.GetMachine(), func() chunking.CutNotes {
		return chunking.NewCutNotes(0)
	}, nil)
	search := &recordingSearch{}
	host := newSearchCallers(search)
	callers := host.asCallers()
	callers.Lent = NewServices(func() Lent {
		return Lent{Vault: host.vault, Search: host.search, Collections: pluginindex.CollectionAccess{Sources: sources}}
	})
	endpoint := &Endpoint{callers: callers}
	mux := http.NewServeMux()
	mux.Handle(numenv1connect.NewSearchServiceHandler(&searchTextEndpoint{searchEndpoint: searchEndpoint{endpoint: endpoint}}, endpoint.newPermissionOption()))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	client := numenv1connect.NewSearchServiceClient(server.Client(), server.URL, connect.WithInterceptors(transport.CreateAuthInterceptor("token-a")))
	return publishedChats{sources: sources, search: search, client: client}
}

func (c publishedChats) setEnabled(t *testing.T, enabled bool) uint64 {
	t.Helper()
	generation, err := c.sources.SetEnabled(t.Context(), domain.Vault{ID: "v1"}, "md.numen.history", "chats", enabled)
	if err != nil {
		t.Fatal(err)
	}
	return generation
}

func (c publishedChats) publishQuestion(t *testing.T, generation uint64) {
	t.Helper()
	hash := sha256.Sum256([]byte(chatQuestion))
	err := c.sources.Publish(t.Context(), domain.Vault{ID: "v1"}, pluginindex.PluginPublication{
		Key:        sourcedomain.PluginKey{Owner: "md.numen.history", Collection: "chats", GroupID: "active", SourceID: "question"},
		Generation: generation, Revision: 1, Hash: hex.EncodeToString(hash[:]), RunID: "run",
	})
	if err != nil {
		t.Fatal(err)
	}
}

func (c publishedChats) searchCurrentChat(t *testing.T) v1.ErrorCode {
	t.Helper()
	res, err := c.client.SearchText(t.Context(), connect.NewRequest(&v1.SearchTextRequest{
		Query: "herons", Kinds: []string{"collection"},
		CollectionFilter: &v1.CollectionFilter{PluginId: "md.numen.history", Collection: "chats", OnlyGroupId: "active", BeforeRunId: "run"},
	}))
	if err != nil {
		t.Fatal(err)
	}
	return res.Msg.GetError()
}

func TestSearchOfTheCurrentChatBeforeItsQuestionIsPublished(t *testing.T) {
	chats := newPublishedChats(t)
	if code := chats.searchCurrentChat(t); code != v1.ErrorCode_ERROR_CODE_NOT_FOUND {
		t.Errorf("before the collection is opened: %v, want not found", code)
	}
	generation := chats.setEnabled(t, true)
	if code := chats.searchCurrentChat(t); code != v1.ErrorCode_ERROR_CODE_NOT_FOUND {
		t.Errorf("before the question is published: %v, want not found", code)
	}
	if len(chats.search.textQueries) != 0 {
		t.Fatalf("searched without a boundary: %+v", chats.search.textQueries)
	}
	chats.publishQuestion(t, generation)
	if code := chats.searchCurrentChat(t); code != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		t.Fatalf("after the publication: %v", code)
	}
	if got := chats.search.textQueries; len(got) != 1 || got[0].ExcludePrefix != "/plugin/md.numen.history/chats/active/question" {
		t.Errorf("searched %+v, want the current question left out", got)
	}
}

func TestSearchOfTheCurrentChatDiscardsResultsWhenTheCollectionClosesDuringSearch(t *testing.T) {
	chats := newPublishedChats(t)
	chats.publishQuestion(t, chats.setEnabled(t, true))
	host := newSearchCallers(&closingChatSearch{sources: chats.sources})
	callers := host.asCallers()
	callers.Lent = NewServices(func() Lent {
		return Lent{Vault: host.vault, Search: host.search, Collections: pluginindex.CollectionAccess{Sources: chats.sources}}
	})
	endpoint := &searchTextEndpoint{searchEndpoint: searchEndpoint{endpoint: &Endpoint{callers: callers}}}
	req := connect.NewRequest(&v1.SearchTextRequest{
		Query: "herons", Kinds: []string{"collection"},
		CollectionFilter: &v1.CollectionFilter{PluginId: "md.numen.history", Collection: "chats", OnlyGroupId: "active", BeforeRunId: "run"},
	})
	req.Header().Set("Authorization", "Bearer token-a")
	got, err := endpoint.SearchText(t.Context(), req)
	if err != nil || got.Msg.GetError() != v1.ErrorCode_ERROR_CODE_DISABLED || len(got.Msg.GetResults()) != 0 {
		t.Errorf("search = %v, error = %v", got, err)
	}
}

type closingChatSearch struct {
	recordingSearch
	sources *pluginindex.PluginSources
}

func (s *closingChatSearch) SearchText(ctx context.Context, v domain.Vault, _ plugin.SearchResultQuery) ([]domain.SearchResult, error) {
	_, err := s.sources.SetEnabled(ctx, v, "md.numen.history", "chats", false)
	return []domain.SearchResult{{Text: "previously visible"}}, err
}

func TestSearchOfTheCurrentChatWithItsCollectionTurnedOff(t *testing.T) {
	chats := newPublishedChats(t)
	chats.publishQuestion(t, chats.setEnabled(t, true))
	chats.setEnabled(t, false)
	if code := chats.searchCurrentChat(t); code != v1.ErrorCode_ERROR_CODE_DISABLED {
		t.Errorf("returned %v, want disabled", code)
	}
}
