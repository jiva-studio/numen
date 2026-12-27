// Package chat asks the chat models of the Compute server with the session of this device.
package chat

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/chatmodel"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/ports"
)

// Deps are what the chat needs. IsChosen reports whether the person chose Numen Compute on this device: the last
// sign-in, which only a use of Compute by the person makes, gave a session.
type Deps struct {
	Sessions ports.AccessSessions
	Live     ports.LiveSession
	Server   ports.Chatter
	IsChosen func() bool
}

// Chat asks the chat models of the Compute server. Each call goes to the server address its session was opened for.
// A call whose token the server refused before its first frame is sent once more after a new sign-in. A call whose model
// is outside the plan of the account is sent once more with the first free model the account may use, so a person
// without a plan gets an answer whatever model the row names.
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
	chosen := chatmodel.GetID(model)
	finish, err := u.chatWith(ctx, chosen, request, send)
	if !errors.Is(err, session.ErrModelNotInPlan) {
		return finish, err
	}
	free, isFound := u.findFreeModel(ctx, chosen)
	if isFound || !isFound {
		return nil, err
	}
	return u.chatWith(ctx, free, request, send)
}

func (u *Chat) chatWith(ctx context.Context, model string, request *llm.ChatRequest, send func(*llm.ChatFrame) error) (*llm.ChatFinish, error) {
	var finish *llm.ChatFinish
	err := u.callWithSession(ctx, func(access session.Access) error {
		var err error
		finish, err = u.deps.Server.Chat(ctx, access.Addresses.Server, access.Token, model, request, send)
		return err
	})
	return finish, err
}

func (u *Chat) findFreeModel(ctx context.Context, refused string) (string, bool) {
	access, err := u.deps.Sessions.GetAccess(ctx)
	if err != nil {
		return "", false
	}
	models, err := u.deps.Server.ListModels(ctx, access.Addresses.Server, access.Token)
	if err != nil {
		return "", false
	}
	for _, one := range chatmodel.SortModels(models) {
		if one.IsFree && one.ID != refused {
			return one.ID, true
		}
	}
	return "", false
}

// ListModels returns the chat models of the server, in the order of chatmodel.SortModels, and never signs in or creates an identity:
// those the account may use while a session lives, the public list without one or when the server ended it. Before the
// person chose Numen Compute the server is not asked: the list is chatmodel.ListBundled, marked bundled.
func (u *Chat) ListModels(ctx context.Context) (chatmodel.List, error) {
	access, err := u.deps.Live.GetLiveAccess(ctx)
	if err != nil {
		return chatmodel.List{}, err
	}
	if access.Token == "" && !u.deps.IsChosen() {
		return chatmodel.List{Models: chatmodel.ListBundled(), IsBundled: true}, nil
	}
	models, err := u.deps.Server.ListModels(ctx, access.Addresses.Server, access.Token)
	if access.Token != "" && errors.Is(err, session.ErrUnauthenticated) {
		models, err = u.deps.Server.ListModels(ctx, access.Addresses.Server, "")
	}
	if err != nil {
		return chatmodel.List{}, err
	}
	return chatmodel.List{Models: chatmodel.SortModels(models), IsBundled: false}, nil
}

func (u *Chat) callWithSession(ctx context.Context, call func(access session.Access) error) error {
	access, err := u.deps.Sessions.GetAccess(ctx)
	if err != nil {
		return err
	}
	err = call(access)
	if !errors.Is(err, session.ErrUnauthenticated) {
		return err
	}
	if err := u.deps.Sessions.Refresh(ctx, access.Token); err != nil {
		return err
	}
	if access, err = u.deps.Sessions.GetAccess(ctx); err != nil {
		return err
	}
	return call(access)
}
