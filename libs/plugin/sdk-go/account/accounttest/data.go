package accounttest

import (
	"context"
	"crypto/rand"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/shared/identity"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

func (f *Fake) readAccountKeys() (identity.AccountKeys, v1.ErrorCode, error) {
	state, code, err := f.read()
	if err != nil || code != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		return identity.AccountKeys{}, code, err
	}
	keys, err := state.OpenAccountKeys()
	return keys, v1.ErrorCode_ERROR_CODE_UNSPECIFIED, err
}

func (s *service) SealData(_ context.Context, req *connect.Request[v1.SealDataRequest]) (*connect.Response[v1.SealDataResponse], error) {
	keys, code, err := s.fake.readAccountKeys()
	if err != nil {
		return nil, err
	}
	if code != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		return connect.NewResponse(&v1.SealDataResponse{Error: code}), nil
	}
	sealed, err := keys.SealForPlugin(rand.Reader, s.fake.pluginID, req.Msg.GetContext(), req.Msg.GetPlain())
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	return connect.NewResponse(&v1.SealDataResponse{Sealed: sealed}), nil
}

func (s *service) OpenData(_ context.Context, req *connect.Request[v1.OpenDataRequest]) (*connect.Response[v1.OpenDataResponse], error) {
	keys, code, err := s.fake.readAccountKeys()
	if err != nil {
		return nil, err
	}
	if code != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		return connect.NewResponse(&v1.OpenDataResponse{Error: code}), nil
	}
	plain, ok := openPluginData(keys, s.fake.pluginID, req.Msg.GetContext(), req.Msg.GetSealed())
	if !ok {
		return connect.NewResponse(&v1.OpenDataResponse{Error: v1.ErrorCode_ERROR_CODE_CANNOT_OPEN}), nil
	}
	return connect.NewResponse(&v1.OpenDataResponse{Plain: plain}), nil
}

func (s *service) OpenSealedBox(_ context.Context, req *connect.Request[v1.OpenSealedBoxRequest]) (*connect.Response[v1.OpenSealedBoxResponse], error) {
	keys, code, err := s.fake.readAccountKeys()
	if err != nil {
		return nil, err
	}
	if code != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		return connect.NewResponse(&v1.OpenSealedBoxResponse{Error: code}), nil
	}
	plain, ok := openPluginBox(keys, s.fake.pluginID, req.Msg.GetContext(), req.Msg.GetSealed())
	if !ok {
		return connect.NewResponse(&v1.OpenSealedBoxResponse{Error: v1.ErrorCode_ERROR_CODE_CANNOT_OPEN}), nil
	}
	return connect.NewResponse(&v1.OpenSealedBoxResponse{Plain: plain}), nil
}

func openPluginData(keys identity.AccountKeys, pluginID string, dataContext, sealed []byte) ([]byte, bool) {
	plain, err := keys.OpenForPlugin(pluginID, dataContext, sealed)
	return plain, err == nil
}

func openPluginBox(keys identity.AccountKeys, pluginID string, boxContext, sealed []byte) ([]byte, bool) {
	plain, err := keys.OpenSealedBox(pluginID, boxContext, sealed)
	return plain, err == nil
}
