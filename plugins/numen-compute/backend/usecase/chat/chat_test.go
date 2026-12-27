package chat_test

import (
	"context"
	"errors"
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

type turn struct{ model, token string }

// server refuses a turn with deniedToken and answers the others. It refuses every session that asks for the models and
// answers the public list.
type server struct {
	deniedToken string
	turns       []turn
	listings    []listing
}

func (s *server) Chat(ctx context.Context, _, token, model string, _ *llm.ChatRequest, _ func(*llm.ChatFrame) error) (*llm.ChatFinish, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.turns = append(s.turns, turn{model: model, token: token})
	if token == s.deniedToken {
		return nil, session.ErrUnauthenticated
	}
	return &llm.ChatFinish{Reason: llm.FinishReason_FINISH_REASON_STOP}, nil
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

// signedIn is the sessions of this device: the token changes with a sign-in, and the sign-in returns signInErr.
type signedIn struct {
	token     string
	accessErr error
	signInErr error
}

func (s *signedIn) GetAccess(ctx context.Context) (session.Access, error) {
	if err := ctx.Err(); err != nil {
		return session.Access{}, err
	}
	return session.Access{Token: s.token, Addresses: session.Addresses{Server: openedServer, SignInServer: ""}}, s.accessErr
}

func (s *signedIn) Refresh(ctx context.Context, failed string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.token = failed + "-renewed"
	return s.signInErr
}

func takeFrame(*llm.ChatFrame) error { return nil }

func TestATurnThatNamesNoModelAsksTheDefaultModel(t *testing.T) {
	remote := &server{}
	chats := chat.New(chat.Deps{Sessions: &signedIn{token: "session-1"}, Live: nil, Server: remote, IsChosen: isChosen})

	for _, model := range []string{"", "example/heron-large"} {
		if finish, err := chats.Chat(t.Context(), model, &llm.ChatRequest{}, takeFrame); err != nil || finish.GetReason() != llm.FinishReason_FINISH_REASON_STOP {
			t.Fatalf("Chat with the model %q = %v, %v, want the end of the turn", model, finish, err)
		}
	}

	want := []turn{{model: chatmodel.DefaultID, token: "session-1"}, {model: "example/heron-large", token: "session-1"}}
	if !slices.Equal(remote.turns, want) {
		t.Errorf("the server got the turns %+v, want %+v", remote.turns, want)
	}
}

func TestATurnIsSentAgainAfterANewSignIn(t *testing.T) {
	remote := &server{deniedToken: "session-1"}
	chats := chat.New(chat.Deps{Sessions: &signedIn{token: "session-1"}, Live: nil, Server: remote, IsChosen: isChosen})

	finish, err := chats.Chat(t.Context(), "example/heron-large", &llm.ChatRequest{}, takeFrame)

	want := []turn{{model: "example/heron-large", token: "session-1"}, {model: "example/heron-large", token: "session-1-renewed"}}
	if err != nil || finish.GetReason() != llm.FinishReason_FINISH_REASON_STOP || !slices.Equal(remote.turns, want) {
		t.Errorf("Chat = %v, %v after the turns %+v, want the end of the turn after %+v", finish, err, remote.turns, want)
	}
}

func TestATurnReturnsTheFailureOfTheSignIn(t *testing.T) {
	signedOut := errors.New("the device was signed out")
	for _, tc := range []struct {
		name     string
		sessions *signedIn
		turns    int
	}{
		{"before the first request", &signedIn{token: "session-1", accessErr: signedOut}, 0},
		{"after the server ended the session", &signedIn{token: "session-1", signInErr: signedOut}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			remote := &server{deniedToken: "session-1"}
			chats := chat.New(chat.Deps{Sessions: tc.sessions, Live: nil, Server: remote, IsChosen: isChosen})

			if _, err := chats.Chat(t.Context(), "", &llm.ChatRequest{}, takeFrame); !errors.Is(err, signedOut) || len(remote.turns) != tc.turns {
				t.Errorf("Chat = %v after %d turns, want %v after %d", err, len(remote.turns), signedOut, tc.turns)
			}
		})
	}
}
