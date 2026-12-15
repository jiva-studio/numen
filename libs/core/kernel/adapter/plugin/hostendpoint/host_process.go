package hostendpoint

import (
	"context"
	"errors"
	"strings"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

var errNoProcesses = errors.New("the host does not stop plugins on request")

// processEndpoint answers the calls of HostProcessService a plugin makes about its own process. The plugin is
// the one the token names.
type processEndpoint struct {
	endpoint *Endpoint
}

func (e *processEndpoint) ReleaseProcess(
	ctx context.Context, req *connect.Request[v1.ReleaseProcessRequest],
) (*connect.Response[v1.ReleaseProcessResponse], error) {
	header := req.Header().Get("Authorization")
	processes := e.endpoint.callers.Processes
	pluginID, err := e.endpoint.Authenticate(header)
	if err != nil {
		if e.endpoint.isStoppingCaller(header) {
			return connect.NewResponse(&v1.ReleaseProcessResponse{}), nil
		}
		return nil, err
	}
	if processes == nil {
		return nil, connect.NewError(connect.CodeUnavailable, errNoProcesses)
	}
	// The process is stopped in the background, after this answer, which the call that asked for it waits for.
	processes.ReleaseProcess(context.WithoutCancel(ctx), pluginID)
	return connect.NewResponse(&v1.ReleaseProcessResponse{}), nil
}

func (e *processEndpoint) KeepProcess(
	_ context.Context, req *connect.Request[v1.KeepProcessRequest],
) (*connect.Response[v1.KeepProcessResponse], error) {
	pluginID, err := e.endpoint.Authenticate(req.Header().Get("Authorization"))
	if err != nil {
		return nil, err
	}
	processes := e.endpoint.callers.Processes
	if processes == nil {
		return nil, connect.NewError(connect.CodeUnavailable, errNoProcesses)
	}
	err = processes.KeepProcess(pluginID, req.Msg.GetKeep())
	switch {
	case errors.Is(err, plugin.ErrNotPersistent):
		return nil, connect.NewError(connect.CodeFailedPrecondition, err)
	case errors.Is(err, errNoProcesses):
		return nil, connect.NewError(connect.CodeUnavailable, err)
	case err != nil:
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	return connect.NewResponse(&v1.KeepProcessResponse{}), nil
}

const (
	maxDetails     = 16
	maxDetailBytes = 96
)

func (e *processEndpoint) ReportDetails(_ context.Context, req *connect.Request[v1.ReportDetailsRequest]) (*connect.Response[v1.ReportDetailsResponse], error) {
	header := req.Header().Get("Authorization")
	id, err := e.endpoint.Authenticate(header)
	if err != nil {
		return nil, err
	}
	processes := e.endpoint.callers.Processes
	if processes == nil {
		return nil, connect.NewError(connect.CodeUnavailable, errNoProcesses)
	}
	details := req.Msg.GetDetails()
	if req.Msg.GetRevision() == 0 {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("missing details revision"))
	}
	if len(details) > maxDetails {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("too many details"))
	}
	seen := make(map[plugin.ProcessDetail]bool, len(details))
	rows := make([]plugin.ProcessDetail, 0, len(details))
	for _, row := range details {
		label, value := row.GetLabel(), row.GetValue()
		if label == "" || value == "" || len(label) > maxDetailBytes || len(value) > maxDetailBytes {
			return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("invalid detail label or value"))
		}
		entry := plugin.ProcessDetail{Label: label, Value: value}
		if seen[entry] {
			return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("duplicate detail"))
		}
		seen[entry] = true
		rows = append(rows, entry)
	}
	if !processes.ReportDetails(id, strings.TrimPrefix(header, bearerPrefix), req.Msg.GetRevision(), rows) {
		return nil, connect.NewError(connect.CodeUnauthenticated, errUnknownCaller)
	}
	return connect.NewResponse(&v1.ReportDetailsResponse{}), nil
}
