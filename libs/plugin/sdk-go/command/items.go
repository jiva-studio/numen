package command

import (
	"context"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

// Item is a choice identified by the ID that RunCommand receives. Title is a key of the locale files of the plugin
// with the values of Params, or a name shown as it is.
type Item struct {
	ID     string
	Title  string
	Params map[string]string
}

// ListItems lists the choices a command offers over the file.
type ListItems func(ctx context.Context, path string) ([]Item, error)

type registeredCommand struct {
	run  Run
	list ListItems
}

func (r *Registry) findListItems(id string) ListItems {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.commands[id].list
}

type itemRegistry interface {
	findListItems(id string) ListItems
}

// ListCommandItems returns the registered choices for the command.
func (s service) ListCommandItems(
	ctx context.Context, req *connect.Request[v1.PluginCommandServiceListCommandItemsRequest],
) (*connect.Response[v1.PluginCommandServiceListCommandItemsResponse], error) {
	answer := &v1.PluginCommandServiceListCommandItemsResponse{}
	registry, ok := s.handler.(itemRegistry)
	if !ok {
		return connect.NewResponse(answer), nil
	}
	list := registry.findListItems(req.Msg.GetCommand())
	if list == nil {
		return connect.NewResponse(answer), nil
	}
	answer.HasItems = true
	items, err := list(ctx, req.Msg.GetPath())
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, connect.NewError(connect.CodeCanceled, ctxErr)
	}
	if err != nil {
		answer.Error = getErrorCode(err)
		answer.Message, _ = describeFailure(req.Msg.GetCommand(), answer.GetError(), err)
		return connect.NewResponse(answer), nil
	}
	for _, item := range items {
		answer.Items = append(answer.Items, &v1.CommandItem{Id: item.ID, Title: item.Title, Params: item.Params})
	}
	return connect.NewResponse(answer), nil
}
