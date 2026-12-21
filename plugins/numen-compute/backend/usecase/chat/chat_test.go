package chat_test

import (
	"context"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/chatmodel"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/chat"
)

const openedServer = "https://compute.example.org"

// live holds a session opened for openedServer, or none where token is empty.
type live struct{ token string }

func (l live) GetLiveAccess(context.Context) (session.Access, error) {
	return session.Access{Token: l.token, Addresses: session.Addresses{Server: openedServer, SignInServer: "https://account.example.org"}}, nil
}

// listing is a request for the list of models: where it went and with which token.
type listing struct{ address, token string }

// server refuses every session and answers the public list.
type server struct{ listings []listing }

func (s *server) Chat(context.Context, string, string, string, *llm.ChatRequest, func(*llm.ChatFrame) error) (*llm.ChatFinish, error) {
	return nil, session.ErrUnreachable
}

func (s *server) ListModels(_ context.Context, address, token string) ([]chatmodel.Model, error) {
	s.listings = append(s.listings, listing{address: address, token: token})
	if token != "" {
		return nil, session.ErrUnauthenticated
	}
	return []chatmodel.Model{{ID: chatmodel.DefaultID, Title: "Gemini Flash"}, {ID: "example/heron-large", Title: "Heron Large"}}, nil
}

func isChosen() bool { return true }

func isNotChosen() bool { return false }

func TestListModelsAsksTheServerTheLiveSessionWasOpenedForAlsoForThePublicList(t *testing.T) {
	remote := &server{}
	chats := chat.New(chat.Deps{Sessions: nil, Live: live{token: "session-1"}, Server: remote, IsChosen: isNotChosen})

	listed, err := chats.ListModels(t.Context())

	want := []listing{{address: openedServer, token: "session-1"}, {address: openedServer, token: ""}}
	if err != nil || len(listed.Models) != 2 || listed.IsBundled || !slices.Equal(remote.listings, want) {
		t.Errorf("models %+v, %v after the requests %+v, want the public list after %+v", listed, err, remote.listings, want)
	}
}

func TestListModelsBeforeTheChoiceAnswersTheBundledListWithoutARequest(t *testing.T) {
	remote := &server{}
	chats := chat.New(chat.Deps{Sessions: nil, Live: live{token: ""}, Server: remote, IsChosen: isNotChosen})

	listed, err := chats.ListModels(t.Context())

	if err != nil || !slices.Equal(listed.Models, chatmodel.ListBundled()) || !listed.IsBundled || len(remote.listings) != 0 {
		t.Errorf("models %+v, %v after the requests %+v, want the bundled list and no request", listed, err, remote.listings)
	}
}

func TestListModelsAfterTheChoiceAsksForThePublicListWithoutASession(t *testing.T) {
	remote := &server{}
	chats := chat.New(chat.Deps{Sessions: nil, Live: live{token: ""}, Server: remote, IsChosen: isChosen})

	listed, err := chats.ListModels(t.Context())

	want := []listing{{address: openedServer, token: ""}}
	if err != nil || len(listed.Models) != 2 || listed.IsBundled || !slices.Equal(remote.listings, want) {
		t.Errorf("models %+v, %v after the requests %+v, want the public list after %+v", listed, err, remote.listings, want)
	}
}
