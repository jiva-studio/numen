package chat_test

import (
	"context"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/domain/chatmodel"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/usecase/chat"
)

func getOpened() session.Addresses {
	return session.Addresses{Server: "https://compute.example.org", SignInServer: "https://account.example.org"}
}

// live holds a session opened for the addresses of getOpened.
type live struct{}

func (live) GetLiveAccess(context.Context) (session.Access, error) {
	return session.Access{Token: "session-1", Addresses: getOpened()}, nil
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
	return []chatmodel.Model{{ID: chatmodel.DefaultID, Title: "Gemini Flash"}}, nil
}

func TestListModelsAsksTheServerTheLiveSessionWasOpenedForAlsoForThePublicList(t *testing.T) {
	remote := &server{}
	chats := chat.New(chat.Deps{Sessions: nil, Live: live{}, Server: remote})

	models, err := chats.ListModels(t.Context())

	want := []listing{{address: getOpened().Server, token: "session-1"}, {address: getOpened().Server, token: ""}}
	if err != nil || len(models) != 1 || !slices.Equal(remote.listings, want) {
		t.Errorf("models %+v, %v after the requests %+v, want the public list after %+v", models, err, remote.listings, want)
	}
}
