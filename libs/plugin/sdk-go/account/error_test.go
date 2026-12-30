package account_test

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/account"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

// hostCall is one call of the client and the handler of a host that answers it with an error code or a failure.
type hostCall struct {
	procedure   string
	send        func(context.Context, *account.Client) error
	buildAnswer func(code v1.ErrorCode, failure error) http.Handler
}

func newHostCall[Req, Res any](procedure string, buildResponse func(v1.ErrorCode) *Res, send func(context.Context, *account.Client) error) hostCall {
	return hostCall{procedure: procedure, send: send, buildAnswer: func(code v1.ErrorCode, failure error) http.Handler {
		return connect.NewUnaryHandler(procedure, func(context.Context, *connect.Request[Req]) (*connect.Response[Res], error) {
			if failure != nil {
				return nil, failure
			}
			return connect.NewResponse(buildResponse(code)), nil
		})
	}}
}

func listHostCalls() map[string]hostCall {
	device, message := []byte("device"), []byte("message")
	return map[string]hostCall{
		"SignAsDevice": newHostCall[v1.SignAsDeviceRequest](numenv1connect.HostAccountServiceSignAsDeviceProcedure,
			func(code v1.ErrorCode) *v1.SignAsDeviceResponse { return &v1.SignAsDeviceResponse{Error: code} },
			func(ctx context.Context, c *account.Client) error { _, err := c.SignAsDevice(ctx, message); return err }),
		"GetPublicIdentity": newHostCall[v1.GetPublicIdentityRequest](numenv1connect.HostAccountServiceGetPublicIdentityProcedure,
			func(code v1.ErrorCode) *v1.GetPublicIdentityResponse {
				return &v1.GetPublicIdentityResponse{Error: code}
			},
			func(ctx context.Context, c *account.Client) error { _, err := c.GetPublicIdentity(ctx); return err }),
		"GetOrCreateIdentity": newHostCall[v1.HostAccountServiceGetOrCreateIdentityRequest](numenv1connect.HostAccountServiceGetOrCreateIdentityProcedure,
			func(code v1.ErrorCode) *v1.HostAccountServiceGetOrCreateIdentityResponse {
				return &v1.HostAccountServiceGetOrCreateIdentityResponse{Error: code}
			},
			func(ctx context.Context, c *account.Client) error { _, err := c.GetOrCreateIdentity(ctx); return err }),
		"SealData": newHostCall[v1.SealDataRequest](numenv1connect.HostAccountServiceSealDataProcedure,
			func(code v1.ErrorCode) *v1.SealDataResponse { return &v1.SealDataResponse{Error: code} },
			func(ctx context.Context, c *account.Client) error {
				_, err := c.SealData(ctx, message, message)
				return err
			}),
		"OpenData": newHostCall[v1.OpenDataRequest](numenv1connect.HostAccountServiceOpenDataProcedure,
			func(code v1.ErrorCode) *v1.OpenDataResponse { return &v1.OpenDataResponse{Error: code} },
			func(ctx context.Context, c *account.Client) error {
				_, err := c.OpenData(ctx, message, message)
				return err
			}),
		"OpenSealedBox": newHostCall[v1.OpenSealedBoxRequest](numenv1connect.HostAccountServiceOpenSealedBoxProcedure,
			func(code v1.ErrorCode) *v1.OpenSealedBoxResponse { return &v1.OpenSealedBoxResponse{Error: code} },
			func(ctx context.Context, c *account.Client) error {
				_, err := c.OpenSealedBox(ctx, message, message)
				return err
			}),
		"GetPendingRestore": newHostCall[v1.GetPendingRestoreRequest](numenv1connect.HostAccountServiceGetPendingRestoreProcedure,
			func(code v1.ErrorCode) *v1.GetPendingRestoreResponse {
				return &v1.GetPendingRestoreResponse{Error: code}
			},
			func(ctx context.Context, c *account.Client) error { _, err := c.GetPendingRestore(ctx); return err }),
		"SignAsRecovery": newHostCall[v1.SignAsRecoveryRequest](numenv1connect.HostAccountServiceSignAsRecoveryProcedure,
			func(code v1.ErrorCode) *v1.SignAsRecoveryResponse { return &v1.SignAsRecoveryResponse{Error: code} },
			func(ctx context.Context, c *account.Client) error {
				_, err := c.SignAsRecovery(ctx, message)
				return err
			}),
		"CompleteRestore": newHostCall[v1.CompleteRestoreRequest](numenv1connect.HostAccountServiceCompleteRestoreProcedure,
			func(code v1.ErrorCode) *v1.CompleteRestoreResponse { return &v1.CompleteRestoreResponse{Error: code} },
			func(ctx context.Context, c *account.Client) error { return c.CompleteRestore(ctx, message) }),
		"PutAccountDeleted": newHostCall[v1.PutAccountDeletedRequest](numenv1connect.HostAccountServicePutAccountDeletedProcedure,
			func(code v1.ErrorCode) *v1.PutAccountDeletedResponse {
				return &v1.PutAccountDeletedResponse{Error: code}
			},
			func(ctx context.Context, c *account.Client) error { return c.PutAccountDeleted(ctx, "3F2A 91C0") }),
		"GetLinkWork": newHostCall[v1.GetLinkWorkRequest](numenv1connect.HostAccountServiceGetLinkWorkProcedure,
			func(code v1.ErrorCode) *v1.GetLinkWorkResponse { return &v1.GetLinkWorkResponse{Error: code} },
			func(ctx context.Context, c *account.Client) error { _, err := c.GetLinkWork(ctx, 0, 0); return err }),
		"SetLinkChannel": newHostCall[v1.SetLinkChannelRequest](numenv1connect.HostAccountServiceSetLinkChannelProcedure,
			func(code v1.ErrorCode) *v1.SetLinkChannelResponse { return &v1.SetLinkChannelResponse{Error: code} },
			func(ctx context.Context, c *account.Client) error { return c.SetLinkChannel(ctx, message) }),
		"PutLinkInbound": newHostCall[v1.PutLinkInboundRequest](numenv1connect.HostAccountServicePutLinkInboundProcedure,
			func(code v1.ErrorCode) *v1.PutLinkInboundResponse { return &v1.PutLinkInboundResponse{Error: code} },
			func(ctx context.Context, c *account.Client) error { return c.PutLinkInbound(ctx, message) }),
		"GetChainPublish": newHostCall[v1.GetChainPublishRequest](numenv1connect.HostAccountServiceGetChainPublishProcedure,
			func(code v1.ErrorCode) *v1.GetChainPublishResponse { return &v1.GetChainPublishResponse{Error: code} },
			func(ctx context.Context, c *account.Client) error { _, err := c.GetChainPublish(ctx); return err }),
		"PutChainPublished": newHostCall[v1.PutChainPublishedRequest](numenv1connect.HostAccountServicePutChainPublishedProcedure,
			func(code v1.ErrorCode) *v1.PutChainPublishedResponse {
				return &v1.PutChainPublishedResponse{Error: code}
			},
			func(ctx context.Context, c *account.Client) error { return c.PutChainPublished(ctx, true, nil) }),
		"AdoptChain": newHostCall[v1.AdoptChainRequest](numenv1connect.HostAccountServiceAdoptChainProcedure,
			func(code v1.ErrorCode) *v1.AdoptChainResponse { return &v1.AdoptChainResponse{Error: code} },
			func(ctx context.Context, c *account.Client) error { return c.AdoptChain(ctx, message) }),
		"PutRevokeBoundaries": newHostCall[v1.PutRevokeBoundariesRequest](numenv1connect.HostAccountServicePutRevokeBoundariesProcedure,
			func(code v1.ErrorCode) *v1.PutRevokeBoundariesResponse {
				return &v1.PutRevokeBoundariesResponse{Error: code}
			},
			func(ctx context.Context, c *account.Client) error {
				_, err := c.PutRevokeBoundaries(ctx, device, nil)
				return err
			}),
		"PutRevokeProgress": newHostCall[v1.PutRevokeProgressRequest](numenv1connect.HostAccountServicePutRevokeProgressProcedure,
			func(code v1.ErrorCode) *v1.PutRevokeProgressResponse {
				return &v1.PutRevokeProgressResponse{Error: code}
			},
			func(ctx context.Context, c *account.Client) error {
				return c.PutRevokeProgress(ctx, device, account.RevokeHeld, "")
			}),
		"PutChainStale": newHostCall[v1.PutChainStaleRequest](numenv1connect.HostAccountServicePutChainStaleProcedure,
			func(code v1.ErrorCode) *v1.PutChainStaleResponse { return &v1.PutChainStaleResponse{Error: code} },
			func(ctx context.Context, c *account.Client) error { return c.PutChainStale(ctx, 3) }),
	}
}

func getNamedErrors() map[v1.ErrorCode]error {
	return map[v1.ErrorCode]error{
		v1.ErrorCode_ERROR_CODE_NO_IDENTITY:        account.ErrNoIdentity,
		v1.ErrorCode_ERROR_CODE_CANNOT_OPEN:        account.ErrCannotOpen,
		v1.ErrorCode_ERROR_CODE_NO_PENDING_RESTORE: account.ErrNoPendingRestore,
		v1.ErrorCode_ERROR_CODE_INVALID_CHAIN:      account.ErrInvalidChain,
		v1.ErrorCode_ERROR_CODE_NO_LINK:            account.ErrNoLink,
		v1.ErrorCode_ERROR_CODE_NO_PENDING_REVOKE:  account.ErrNoPendingRevoke,
		v1.ErrorCode_ERROR_CODE_KEY_STORE_FAILED:   account.ErrKeyStore,
	}
}

func isNamedError(err error) bool {
	for _, named := range getNamedErrors() {
		if errors.Is(err, named) {
			return true
		}
	}
	return false
}

func TestClient_ReturnsTheErrorOfTheCodeInTheResponseOfEveryCall(t *testing.T) {
	for name, call := range listHostCalls() {
		for code, want := range getNamedErrors() {
			client := dialHandler(t, call.procedure, call.buildAnswer(code, nil))

			if err := call.send(t.Context(), client); !errors.Is(err, want) {
				t.Errorf("%s with the code %s: error = %v, want %v", name, code, err, want)
			}
		}
	}
}

func TestClient_ReturnsNoNamedErrorForACodeItDoesNotKnow(t *testing.T) {
	for name, call := range listHostCalls() {
		client := dialHandler(t, call.procedure, call.buildAnswer(v1.ErrorCode_ERROR_CODE_READ_ONLY, nil))

		if err := call.send(t.Context(), client); err == nil || isNamedError(err) {
			t.Errorf("%s: error = %v, want an error that is none of the named ones", name, err)
		}
	}
}

func TestClient_ReturnsTheFailureOfTheHostAsNoNamedError(t *testing.T) {
	failure := connect.NewError(connect.CodeInternal, errors.New("the keychain does not answer"))
	for name, call := range listHostCalls() {
		client := dialHandler(t, call.procedure, call.buildAnswer(v1.ErrorCode_ERROR_CODE_UNSPECIFIED, failure))

		if err := call.send(t.Context(), client); connect.CodeOf(err) != connect.CodeInternal || isNamedError(err) {
			t.Errorf("%s: error = %v, want the failure of the host", name, err)
		}
	}
}
