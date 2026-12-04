package server

import (
	"context"

	"connectrpc.com/connect"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

// EventHandler receives an event the plugin's manifest subscribes to in activationEvents.
type EventHandler func(ctx context.Context, event string) error

// WithEventHandler mounts numen.v1.PluginEventService, which hands each delivered event to fn.
// A server without one, or given nil, does not accept events. A server takes one event handler: a
// second mounts the same service again, which panics like any pattern registered twice.
func WithEventHandler(fn EventHandler) Option {
	return func(s *Server) {
		if fn == nil {
			return
		}
		s.RegisterAuthenticated(numenv1connect.NewPluginEventServiceHandler(eventServer{handle: fn}))
	}
}

// eventServer implements numen.v1.PluginEventService.
type eventServer struct {
	numenv1connect.UnimplementedPluginEventServiceHandler
	handle EventHandler
}

// DeliverEvent answers an error of the handler as ERROR_CODE_INTERNAL with the error text; the call
// itself succeeds.
func (s eventServer) DeliverEvent(
	ctx context.Context,
	req *connect.Request[v1.DeliverEventRequest],
) (*connect.Response[v1.DeliverEventResponse], error) {
	answer := &v1.DeliverEventResponse{}
	if err := s.handle(ctx, req.Msg.GetEvent()); err != nil {
		answer.Error = v1.ErrorCode_ERROR_CODE_INTERNAL
		answer.Detail = err.Error()
	}
	return connect.NewResponse(answer), nil
}
