package commandbridge

import (
	"context"
	"errors"
	"testing"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/transport"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

type itemPlugin struct {
	commandPlugin
	reply *v1.PluginCommandServiceListCommandItemsResponse
}

func (p *itemPlugin) ListCommandItems(
	ctx context.Context, req *connect.Request[v1.PluginCommandServiceListCommandItemsRequest],
) (*connect.Response[v1.PluginCommandServiceListCommandItemsResponse], error) {
	if req.Msg.GetCommand() != "app:file.createText" || req.Msg.GetPath() != "talks/a.mp3" {
		return nil, connect.NewError(connect.CodeInvalidArgument, ErrBadArguments)
	}
	if _, ok := ctx.Deadline(); !ok {
		return nil, connect.NewError(connect.CodeInternal, errors.New("the item list has no deadline"))
	}
	return connect.NewResponse(p.reply), nil
}

func TestListFileItemsDistinguishesLegacyPluginAndEmptyList(t *testing.T) {
	const legacy = "md.numen.legacy"
	const listing = "md.numen.listing"
	backend := &itemPlugin{reply: &v1.PluginCommandServiceListCommandItemsResponse{HasItems: true}}
	host := &commandHost{
		endpoints: map[string]transport.Endpoint{
			legacy:  serveCommandPlugin(t, &commandPlugin{}),
			listing: serveCommandPlugin(t, backend),
		},
	}
	commands := Open(host)
	unsupported, err := commands.ListFileItems(t.Context(), legacy, "app:file.createText", "talks/a.mp3")
	if err != nil || unsupported != nil {
		t.Errorf("legacy plugin returned %v, %v, want no list", unsupported, err)
	}
	list, err := commands.ListFileItems(t.Context(), listing, "app:file.createText", "talks/a.mp3")
	if err != nil || list == nil || len(list) != 0 {
		t.Errorf("plugin with an empty list returned %v, %v", list, err)
	}
	if host.acquired != 2 || host.released != 2 {
		t.Errorf("acquired %d references, gave back %d", host.acquired, host.released)
	}
}
