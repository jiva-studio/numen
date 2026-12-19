package hostendpoint

import (
	"context"
	"errors"
	"net/http"

	"connectrpc.com/connect"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
	identitylib "github.com/jiva-studio/numen/libs/shared/identity"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

const (
	boundaryHashSize = 32
	maxRevokeDetail  = 500
)

var (
	errBoundary         = errors.New("a boundary has a log id of 1 to 32 bytes, a version of 1 or more and a hash of 32 bytes")
	errDeclineBoundary  = errors.New("a declined revoke carries no boundaries")
	errRevokeProgress   = errors.New("the progress of a revoke is signed out, held, boundary stale or failed")
	errRevokeDetailSize = errors.New("the reason of a failed revoke has at most 500 characters")
)

func (e *accountEndpoint) getRevokeOf(header http.Header) (string, AccountRevoke, error) {
	pluginID, err := e.auth.Authenticate(header.Get("Authorization"))
	if err != nil {
		return "", nil, err
	}
	revoke := e.calls.Revoke
	if revoke == nil {
		return "", nil, connect.NewError(connect.CodeUnavailable, errNoAccount)
	}
	return pluginID, revoke, nil
}

func (e *accountEndpoint) PutRevokeBoundaries(
	ctx context.Context, req *connect.Request[v1.PutRevokeBoundariesRequest],
) (*connect.Response[v1.PutRevokeBoundariesResponse], error) {
	pluginID, revoke, err := e.getRevokeOf(req.Header())
	if err != nil {
		return nil, err
	}
	boundaries, err := readBoundaries(req.Msg.GetBoundaries())
	if err != nil {
		return nil, err
	}
	if req.Msg.GetIsDeclined() && len(boundaries) > 0 {
		return nil, connect.NewError(connect.CodeInvalidArgument, errDeclineBoundary)
	}
	signed, err := revoke.PutRevokeBoundaries(ctx, pluginID, req.Msg.GetDeviceSignKey(), boundaries, req.Msg.GetIsDeclined())
	if err != nil {
		if code, ok := getAccountErrorCode(err); ok {
			return connect.NewResponse(&v1.PutRevokeBoundariesResponse{Error: code}), nil
		}
		return nil, connect.NewError(connect.CodeInternal, errAccountFailure)
	}
	return connect.NewResponse(&v1.PutRevokeBoundariesResponse{Chain: signed}), nil
}

func (e *accountEndpoint) PutRevokeProgress(
	ctx context.Context, req *connect.Request[v1.PutRevokeProgressRequest],
) (*connect.Response[v1.PutRevokeProgressResponse], error) {
	_, revoke, err := e.getRevokeOf(req.Header())
	if err != nil {
		return nil, err
	}
	progress, isKnown := readRevokeProgress(req.Msg.GetProgress())
	if !isKnown {
		return nil, connect.NewError(connect.CodeInvalidArgument, errRevokeProgress)
	}
	if len([]rune(req.Msg.GetDetail())) > maxRevokeDetail {
		return nil, connect.NewError(connect.CodeInvalidArgument, errRevokeDetailSize)
	}
	if err := revoke.PutRevokeProgress(ctx, req.Msg.GetDeviceSignKey(), progress, req.Msg.GetDetail()); err != nil {
		if code, ok := getAccountErrorCode(err); ok {
			return connect.NewResponse(&v1.PutRevokeProgressResponse{Error: code}), nil
		}
		return nil, connect.NewError(connect.CodeInternal, errAccountFailure)
	}
	return connect.NewResponse(&v1.PutRevokeProgressResponse{}), nil
}

func (e *accountEndpoint) PutChainStale(
	ctx context.Context, req *connect.Request[v1.PutChainStaleRequest],
) (*connect.Response[v1.PutChainStaleResponse], error) {
	_, chain, err := e.getChainOf(req.Header())
	if err != nil {
		return nil, err
	}
	if err := chain.PutChainStale(ctx, req.Msg.GetChainLength()); err != nil {
		if code, ok := getAccountErrorCode(err); ok {
			return connect.NewResponse(&v1.PutChainStaleResponse{Error: code}), nil
		}
		return nil, connect.NewError(connect.CodeInternal, errAccountFailure)
	}
	return connect.NewResponse(&v1.PutChainStaleResponse{}), nil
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

func readRevokeProgress(progress v1.RevokeProgress) (identitydomain.RevokeProgress, bool) {
	switch progress {
	case v1.RevokeProgress_REVOKE_PROGRESS_UNSPECIFIED:
		return 0, false
	case v1.RevokeProgress_REVOKE_PROGRESS_SIGNED_OUT:
		return identitydomain.RevokeSignedOut, true
	case v1.RevokeProgress_REVOKE_PROGRESS_HELD:
		return identitydomain.RevokeHeld, true
	case v1.RevokeProgress_REVOKE_PROGRESS_BOUNDARY_STALE:
		return identitydomain.RevokeBoundaryStale, true
	case v1.RevokeProgress_REVOKE_PROGRESS_FAILED:
		return identitydomain.RevokeFailed, true
	}
	return 0, false
}

func getRevokeProgressCode(progress identitydomain.RevokeProgress) v1.RevokeProgress {
	switch progress {
	case identitydomain.RevokeSignedOut:
		return v1.RevokeProgress_REVOKE_PROGRESS_SIGNED_OUT
	case identitydomain.RevokeHeld:
		return v1.RevokeProgress_REVOKE_PROGRESS_HELD
	case identitydomain.RevokeBoundaryStale, identitydomain.RevokeFailed:
		return v1.RevokeProgress_REVOKE_PROGRESS_UNSPECIFIED
	}
	return v1.RevokeProgress_REVOKE_PROGRESS_UNSPECIFIED
}
