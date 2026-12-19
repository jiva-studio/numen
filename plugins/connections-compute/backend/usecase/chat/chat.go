// Package chat asks the chat models of the Compute server with the session of this device.
package chat

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/domain/chatmodel"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/ports"
)

// Deps are what the chat needs.
type Deps struct {
	Sessions ports.Sessions
	Live     ports.LiveSession
	Server   ports.Chatter
}

// Chat asks the chat models of the Compute server. A call whose token the server refused before its first frame
// is sent once more after a new sign-in.
type Chat struct {
	deps Deps
}

// New returns the chat over the dependencies.
func New(deps Deps) *Chat {
	return &Chat{deps: deps}
}

// Chat sends the frames of the next turn of the model, chatmodel.DefaultID where model is empty, and returns why
// the turn ended.
func (u *Chat) Chat(ctx context.Context, model string, request *llm.ChatRequest, send func(*llm.ChatFrame) error) (*llm.ChatFinish, error) {
	var finish *llm.ChatFinish
	err := u.callWithSession(ctx, func(token string) error {
		var err error
		finish, err = u.deps.Server.Chat(ctx, token, chatmodel.GetID(model), request, send)
		return err
	})
	return finish, err
}

// ListModels returns the chat models of the server, chatmodel.DefaultID first, and never signs in or creates an identity:
// those the account may use while a session lives, the public list without one or when the server ended it.
func (u *Chat) ListModels(ctx context.Context) ([]chatmodel.Model, error) {
	token, err := u.deps.Live.GetLiveToken(ctx)
	if err != nil {
		return nil, err
	}
	models, err := u.deps.Server.ListModels(ctx, token)
	if token != "" && errors.Is(err, session.ErrUnauthenticated) {
		models, err = u.deps.Server.ListModels(ctx, "")
	}
	if err != nil {
		return nil, err
	}
	return chatmodel.PutDefaultFirst(models), nil
}

func (u *Chat) callWithSession(ctx context.Context, call func(token string) error) error {
	token, err := u.deps.Sessions.GetToken(ctx)
	if err != nil {
		return err
	}
	err = call(token)
	if !errors.Is(err, session.ErrUnauthenticated) {
		return err
	}
	if err := u.deps.Sessions.Refresh(ctx, token); err != nil {
		return err
	}
	if token, err = u.deps.Sessions.GetToken(ctx); err != nil {
		return err
	}
	return call(token)
}
