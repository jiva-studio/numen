package commandbridge

import (
	"context"
	"errors"
	"fmt"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/bridge"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/lifecycle"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

// ListFileItems asks a backend about a file, holding a plugin reference for the call.
func (c Commands) ListFileItems(
	ctx context.Context, pluginID, command, path string,
) (items []plugin.CommandItem, err error) {
	ctx, cancel := context.WithTimeout(ctx, lifecycle.DefaultActivationPolicy().Timeout)
	defer cancel()
	purpose := plugin.Purpose{Text: "lease.listCommandItems", Params: map[string]string{"command": command}}
	client, lease, err := bridge.Open(ctx, c.host, pluginID, purpose, numenv1connect.NewPluginCommandServiceClient)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, lease.Close()) }()

	res, err := client.ListCommandItems(ctx, connect.NewRequest(&v1.PluginCommandServiceListCommandItemsRequest{Command: command, Path: path}))
	if connect.CodeOf(err) == connect.CodeUnimplemented {
		return nil, nil
	}
	if err != nil {
		return nil, readCommandError(ctx, pluginID, err)
	}
	if res.Msg.GetError() != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		return nil, &plugin.CommandFailedError{Message: res.Msg.GetMessage()}
	}
	if !res.Msg.GetHasItems() {
		return nil, nil
	}
	items = make([]plugin.CommandItem, 0, len(res.Msg.GetItems()))
	seen := make(map[string]struct{}, len(res.Msg.GetItems()))
	for _, one := range res.Msg.GetItems() {
		id := one.GetId()
		if _, exists := seen[id]; exists || id == "" || one.GetTitle() == "" {
			return nil, fmt.Errorf("%w: invalid item %q from %s", plugin.ErrBadArguments, id, pluginID)
		}
		seen[id] = struct{}{}
		items = append(items, plugin.CommandItem{ID: id, Title: one.GetTitle(), Params: one.GetParams()})
	}
	return items, nil
}
