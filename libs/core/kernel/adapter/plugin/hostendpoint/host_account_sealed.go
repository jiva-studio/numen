package hostendpoint

import (
	"context"
	"errors"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

const (
	maxSealPlain  = 32 << 10
	maxOpenSealed = maxSealPlain + 256
	maxBoxBytes   = 1 << 10
)

var (
	errDataSize = errors.New("the data to seal has at most 32 KiB")
	errBoxSize  = errors.New("the box to open has at most 1 KiB")
)

var errLinkSize = errors.New("a link call carries 1 to 262144 bytes, a channel 16")

func (e *accountEndpoint) SealData(
	ctx context.Context, req *connect.Request[v1.SealDataRequest],
) (*connect.Response[v1.SealDataResponse], error) {
	pluginID, account, err := getPart(e.auth, req.Header(), e.calls.Account)
	if err != nil {
		return nil, err
	}
	if len(req.Msg.GetPlain()) > maxSealPlain {
		return nil, connect.NewError(connect.CodeInvalidArgument, errDataSize)
	}
	sealed, err := account.SealData(ctx, pluginID, req.Msg.GetContext(), req.Msg.GetPlain())
	if err != nil {
		if code, ok := getAccountErrorCode(err); ok {
			return connect.NewResponse(&v1.SealDataResponse{Error: code}), nil
		}
		return nil, connect.NewError(connect.CodeInternal, errAccountFailure)
	}
	return connect.NewResponse(&v1.SealDataResponse{Sealed: sealed}), nil
}

func (e *accountEndpoint) OpenData(
	ctx context.Context, req *connect.Request[v1.OpenDataRequest],
) (*connect.Response[v1.OpenDataResponse], error) {
	pluginID, account, err := getPart(e.auth, req.Header(), e.calls.Account)
	if err != nil {
		return nil, err
	}
	if len(req.Msg.GetSealed()) > maxOpenSealed {
		return nil, connect.NewError(connect.CodeInvalidArgument, errDataSize)
	}
	plain, err := account.OpenData(ctx, pluginID, req.Msg.GetContext(), req.Msg.GetSealed())
	if err != nil {
		if code, ok := getAccountErrorCode(err); ok {
			return connect.NewResponse(&v1.OpenDataResponse{Error: code}), nil
		}
		return nil, connect.NewError(connect.CodeInternal, errAccountFailure)
	}
	return connect.NewResponse(&v1.OpenDataResponse{Plain: plain}), nil
}

func (e *accountEndpoint) GetPendingRestore(
	ctx context.Context, req *connect.Request[v1.GetPendingRestoreRequest],
) (*connect.Response[v1.GetPendingRestoreResponse], error) {
	_, restore, err := getPart(e.auth, req.Header(), e.calls.Setup)
	if err != nil {
		return nil, err
	}
	pending, err := restore.GetPendingRestore(ctx)
	if err != nil {
		if code, ok := getAccountErrorCode(err); ok {
			return connect.NewResponse(&v1.GetPendingRestoreResponse{Error: code}), nil
		}
		return nil, connect.NewError(connect.CodeInternal, errAccountFailure)
	}
	return connect.NewResponse(&v1.GetPendingRestoreResponse{
		IsPending:     pending.IsPending,
		RootSignKey:   pending.RootSignKey,
		DeviceSignKey: pending.DeviceSignKey,
	}), nil
}

func (e *accountEndpoint) SignAsRecovery(
	ctx context.Context, req *connect.Request[v1.SignAsRecoveryRequest],
) (*connect.Response[v1.SignAsRecoveryResponse], error) {
	pluginID, restore, err := getPart(e.auth, req.Header(), e.calls.Setup)
	if err != nil {
		return nil, err
	}
	message := req.Msg.GetMessage()
	if len(message) == 0 || len(message) > maxSignedMessage {
		return nil, connect.NewError(connect.CodeInvalidArgument, errMessageSize)
	}
	signature, err := restore.SignAsRecovery(ctx, pluginID, message)
	if err != nil {
		if code, ok := getAccountErrorCode(err); ok {
			return connect.NewResponse(&v1.SignAsRecoveryResponse{Error: code}), nil
		}
		return nil, connect.NewError(connect.CodeInternal, errAccountFailure)
	}
	return connect.NewResponse(&v1.SignAsRecoveryResponse{Signature: signature}), nil
}

func (e *accountEndpoint) CompleteRestore(
	ctx context.Context, req *connect.Request[v1.CompleteRestoreRequest],
) (*connect.Response[v1.CompleteRestoreResponse], error) {
	pluginID, restore, err := getPart(e.auth, req.Header(), e.calls.Setup)
	if err != nil {
		return nil, err
	}
	if err := restore.CompleteRestore(ctx, pluginID, req.Msg.GetChain()); err != nil {
		if code, ok := getAccountErrorCode(err); ok {
			return connect.NewResponse(&v1.CompleteRestoreResponse{Error: code}), nil
		}
		return nil, connect.NewError(connect.CodeInternal, errAccountFailure)
	}
	return connect.NewResponse(&v1.CompleteRestoreResponse{}), nil
}

func (e *accountEndpoint) PutAccountDeleted(
	ctx context.Context, req *connect.Request[v1.PutAccountDeletedRequest],
) (*connect.Response[v1.PutAccountDeletedResponse], error) {
	_, setup, err := getPart(e.auth, req.Header(), e.calls.Setup)
	if err != nil {
		return nil, err
	}
	if err := setup.PutAccountDeleted(ctx, req.Msg.GetAccountFingerprint()); err != nil {
		if code, ok := getAccountErrorCode(err); ok {
			return connect.NewResponse(&v1.PutAccountDeletedResponse{Error: code}), nil
		}
		return nil, connect.NewError(connect.CodeInternal, errAccountFailure)
	}
	return connect.NewResponse(&v1.PutAccountDeletedResponse{}), nil
}

func (e *accountEndpoint) OpenSealedBox(
	ctx context.Context, req *connect.Request[v1.OpenSealedBoxRequest],
) (*connect.Response[v1.OpenSealedBoxResponse], error) {
	pluginID, account, err := getPart(e.auth, req.Header(), e.calls.Account)
	if err != nil {
		return nil, err
	}
	if len(req.Msg.GetSealed()) > maxBoxBytes {
		return nil, connect.NewError(connect.CodeInvalidArgument, errBoxSize)
	}
	plain, err := account.OpenSealedBox(ctx, pluginID, req.Msg.GetContext(), req.Msg.GetSealed())
	if err != nil {
		if code, ok := getAccountErrorCode(err); ok {
			return connect.NewResponse(&v1.OpenSealedBoxResponse{Error: code}), nil
		}
		return nil, connect.NewError(connect.CodeInternal, errAccountFailure)
	}
	return connect.NewResponse(&v1.OpenSealedBoxResponse{Plain: plain}), nil
}
