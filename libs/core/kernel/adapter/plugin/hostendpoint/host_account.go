package hostendpoint

import (
	"context"
	"errors"
	"net/http"

	"connectrpc.com/connect"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

const maxSignedMessage = 4096

var (
	errNoAccount      = errors.New("the host keeps no identity for plugins")
	errMessageSize    = errors.New("the message to sign has 1 to 4096 bytes")
	errAccountFailure = errors.New("the identity of this device could not be read")
)

// accountEndpoint answers the calls of HostAccountService. The plugin is the one the token names; the
// request names none. Every call needs the permission identity, or identity:link for the link, chain and restore calls.
type accountEndpoint struct {
	numenv1connect.UnimplementedHostAccountServiceHandler

	auth  authority
	calls AccountCalls
}

// authority tells which plugin made a call.
type authority interface {
	Authenticate(header string) (string, error)
}

func (e *accountEndpoint) SignAsDevice(
	ctx context.Context, req *connect.Request[v1.SignAsDeviceRequest],
) (*connect.Response[v1.SignAsDeviceResponse], error) {
	pluginID, err := e.auth.Authenticate(req.Header().Get("Authorization"))
	if err != nil {
		return nil, err
	}
	account := e.calls.Account
	if account == nil {
		return nil, connect.NewError(connect.CodeUnavailable, errNoAccount)
	}
	message := req.Msg.GetMessage()
	if len(message) == 0 || len(message) > maxSignedMessage {
		return nil, connect.NewError(connect.CodeInvalidArgument, errMessageSize)
	}
	signature, err := account.SignAsDevice(ctx, pluginID, message)
	if err != nil {
		if code, ok := getAccountErrorCode(err); ok {
			return connect.NewResponse(&v1.SignAsDeviceResponse{Error: code}), nil
		}
		return nil, connect.NewError(connect.CodeInternal, errAccountFailure)
	}
	return connect.NewResponse(&v1.SignAsDeviceResponse{Signature: signature}), nil
}

func (e *accountEndpoint) GetPublicIdentity(
	ctx context.Context, req *connect.Request[v1.GetPublicIdentityRequest],
) (*connect.Response[v1.GetPublicIdentityResponse], error) {
	_, account, err := getPart(e.auth, req.Header(), e.calls.Account)
	if err != nil {
		return nil, err
	}
	public, code, err := readPublic(ctx, account.GetPublicIdentity)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&v1.GetPublicIdentityResponse{
		AccountFingerprint: public.AccountFingerprint, DeviceFingerprint: public.DeviceFingerprint, DeviceSignKey: public.DeviceSignKey,
		Chain: public.Chain, KeyEpoch: public.KeyEpoch, ChainLength: checkedint.ClampUint32(public.ChainLength), IsRevoked: public.IsRevoked, IsBackedUp: public.IsBackedUp,
		Error: code,
	}), nil
}

func (e *accountEndpoint) GetOrCreateIdentity(
	ctx context.Context, req *connect.Request[v1.HostAccountServiceGetOrCreateIdentityRequest],
) (*connect.Response[v1.HostAccountServiceGetOrCreateIdentityResponse], error) {
	_, setup, err := getPart(e.auth, req.Header(), e.calls.Setup)
	if err != nil {
		return nil, err
	}
	public, code, err := readPublic(ctx, setup.GetOrCreateIdentity)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&v1.HostAccountServiceGetOrCreateIdentityResponse{
		AccountFingerprint: public.AccountFingerprint, DeviceFingerprint: public.DeviceFingerprint, DeviceSignKey: public.DeviceSignKey,
		Chain: public.Chain, KeyEpoch: public.KeyEpoch, ChainLength: checkedint.ClampUint32(public.ChainLength), IsRevoked: public.IsRevoked, IsBackedUp: public.IsBackedUp,
		Error: code,
	}), nil
}

func readPublic(
	ctx context.Context, read func(context.Context) (identitydomain.Public, error),
) (identitydomain.Public, v1.ErrorCode, error) {
	public, err := read(ctx)
	if err == nil {
		return public, v1.ErrorCode_ERROR_CODE_UNSPECIFIED, nil
	}
	if code, ok := getAccountErrorCode(err); ok {
		return identitydomain.Public{}, code, nil
	}
	return identitydomain.Public{}, v1.ErrorCode_ERROR_CODE_UNSPECIFIED, connect.NewError(connect.CodeInternal, errAccountFailure)
}

type accountRefusal struct {
	target error
	code   v1.ErrorCode
}

func getAccountRefusals() []accountRefusal {
	return []accountRefusal{
		{identitydomain.ErrNoIdentity, v1.ErrorCode_ERROR_CODE_NO_IDENTITY},
		{identitydomain.ErrNoChain, v1.ErrorCode_ERROR_CODE_NO_IDENTITY},
		{identitydomain.ErrCannotOpen, v1.ErrorCode_ERROR_CODE_CANNOT_OPEN},
		{identitydomain.ErrNoPendingRestore, v1.ErrorCode_ERROR_CODE_NO_PENDING_RESTORE},
		{identitydomain.ErrInvalidChain, v1.ErrorCode_ERROR_CODE_INVALID_CHAIN},
		{identitydomain.ErrChainOutdated, v1.ErrorCode_ERROR_CODE_INVALID_CHAIN},
		{identitydomain.ErrIdentityExists, v1.ErrorCode_ERROR_CODE_ALREADY_EXISTS},
		{identitydomain.ErrNoLink, v1.ErrorCode_ERROR_CODE_NO_LINK},
		{identitydomain.ErrNoPendingRevoke, v1.ErrorCode_ERROR_CODE_NO_PENDING_REVOKE},
		{identitydomain.ErrKeyStore, v1.ErrorCode_ERROR_CODE_KEY_STORE_FAILED},
		{identitydomain.ErrRestorePending, v1.ErrorCode_ERROR_CODE_CONFLICT},
	}
}

func getAccountErrorCode(err error) (v1.ErrorCode, bool) {
	for _, refusal := range getAccountRefusals() {
		if errors.Is(err, refusal.target) {
			return refusal.code, true
		}
	}
	return v1.ErrorCode_ERROR_CODE_UNSPECIFIED, false
}

func getPart[T comparable](auth authority, header http.Header, part T) (string, T, error) {
	var none T
	pluginID, err := auth.Authenticate(header.Get("Authorization"))
	if err != nil {
		return "", none, err
	}
	if part == none {
		return "", none, connect.NewError(connect.CodeUnavailable, errNoAccount)
	}
	return pluginID, part, nil
}
