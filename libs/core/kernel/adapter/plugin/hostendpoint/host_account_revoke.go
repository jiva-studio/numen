package hostendpoint

import (
	"context"
	"errors"

	"connectrpc.com/connect"

	identitylib "github.com/jiva-studio/numen/libs/shared/identity"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

const boundaryHashSize = 32

var errBoundary = errors.New("a boundary has a log id of 1 to 32 bytes, a version of 1 or more and a hash of 32 bytes")

func (e *accountEndpoint) PutRevokeBoundaries(
	ctx context.Context, req *connect.Request[v1.PutRevokeBoundariesRequest],
) (*connect.Response[v1.PutRevokeBoundariesResponse], error) {
	chain, err := e.getChainOf(req.Header())
	if err != nil {
		return nil, err
	}
	boundaries, err := readBoundaries(req.Msg.GetBoundaries())
	if err != nil {
		return nil, err
	}
	signed, err := chain.PutRevokeBoundaries(ctx, req.Msg.GetDeviceSignKey(), boundaries)
	if err != nil {
		if code, ok := getAccountErrorCode(err); ok {
			return connect.NewResponse(&v1.PutRevokeBoundariesResponse{Error: code}), nil
		}
		return nil, connect.NewError(connect.CodeInternal, errAccountFailure)
	}
	return connect.NewResponse(&v1.PutRevokeBoundariesResponse{Chain: signed}), nil
}

func readBoundaries(positions []*v1.LogPosition) ([]identitylib.LogPosition, error) {
	boundaries := make([]identitylib.LogPosition, 0, len(positions))
	for _, position := range positions {
		log, hash := position.GetLog(), position.GetHash()
		if len(log) == 0 || len(log) > identitylib.MaxLogIDSize || position.GetVersion() == 0 || len(hash) != boundaryHashSize {
			return nil, connect.NewError(connect.CodeInvalidArgument, errBoundary)
		}
		boundaries = append(boundaries, identitylib.LogPosition{Log: log, Version: position.GetVersion(), Hash: [boundaryHashSize]byte(hash)})
	}
	return boundaries, nil
}
