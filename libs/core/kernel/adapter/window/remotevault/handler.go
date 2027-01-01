// Package remotevault serves a window's RemoteVaultService: the vaults a plugin keeps remotely, listed next
// to the local vaults, the call that opens one in a new local folder and the call that removes the copy of one from
// this device.
package remotevault

import (
	"context"
	"errors"
	"net/http"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/shared/protocol/errorparams"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"

	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/rpcerror"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/vault"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// Window is the window the service answers for: the vault it shows now.
type Window interface {
	GetCurrentVault() domain.Vault
}

// Handler answers RemoteVaultService.
type Handler struct {
	window  Window
	list    *vault.ListRemoteVaults
	suggest *vault.SuggestVaultPath
	open    *vault.OpenRemoteVault
	remove  *vault.RemoveVaultCopy
}

var _ numenv1connect.RemoteVaultServiceHandler = (*Handler)(nil)

// NewHandler is the handler of RemoteVaultService over the window and its use cases.
func NewHandler(
	window Window, list *vault.ListRemoteVaults, suggest *vault.SuggestVaultPath, open *vault.OpenRemoteVault, remove *vault.RemoveVaultCopy,
) *Handler {
	return &Handler{window: window, list: list, suggest: suggest, open: open, remove: remove}
}

// NewRoute is where the remote vault service answers: its path and the handler of its calls. Each call goes
// through counted.
func NewRoute(handler *Handler, counted connect.HandlerOption) (string, http.Handler) {
	return numenv1connect.NewRemoteVaultServiceHandler(handler, counted)
}

// ListRemoteVaults lists the remote vaults the provider offers, and none when it offers none. A provider that
// refuses to list answers FailedPrecondition with the key and the params of its reason.
func (h *Handler) ListRemoteVaults(
	ctx context.Context, _ *connect.Request[v1.RemoteVaultServiceListRemoteVaultsRequest],
) (*connect.Response[v1.RemoteVaultServiceListRemoteVaultsResponse], error) {
	listed, err := h.list.Execute(ctx)
	if refused, ok := errors.AsType[vaultdomain.RemoteListRefusedError](err); ok {
		return nil, errorparams.NewError(connect.CodeFailedPrecondition, refused.Reason, refused.Params)
	}
	if err != nil {
		return nil, connect.NewError(connect.CodeUnavailable, errors.New("the remote vault list is unavailable"))
	}
	out := &v1.RemoteVaultServiceListRemoteVaultsResponse{Vaults: make([]*v1.RemoteVault, 0, len(listed))}
	for _, one := range listed {
		out.Vaults = append(out.Vaults, &v1.RemoteVault{
			RemoteId: one.RemoteID, Name: one.Name, SizeBytes: one.SizeBytes, VaultId: string(one.VaultID),
		})
	}
	return connect.NewResponse(out), nil
}

// SuggestVaultPath names the folder of a new vault of the name.
func (h *Handler) SuggestVaultPath(
	_ context.Context, r *connect.Request[v1.SuggestVaultPathRequest],
) (*connect.Response[v1.SuggestVaultPathResponse], error) {
	suggested, err := h.suggest.Execute(r.Msg.GetName(), r.Msg.GetFolder())
	if err != nil {
		return nil, newOpenError(err)
	}
	return connect.NewResponse(&v1.SuggestVaultPathResponse{
		Folder: suggested.Folder, Path: suggested.Path, IsTaken: suggested.IsTaken,
	}), nil
}

// OpenRemoteVault makes the folder at the path, registers it as a vault and connects the remote vault to it.
func (h *Handler) OpenRemoteVault(
	ctx context.Context, r *connect.Request[v1.OpenRemoteVaultRequest],
) (*connect.Response[v1.OpenRemoteVaultResponse], error) {
	if r.Msg.GetRemoteId() == "" {
		return connect.NewResponse(&v1.OpenRemoteVaultResponse{Error: v1.ErrorCode_ERROR_CODE_INVALID}), nil
	}
	id, err := h.open.Execute(ctx, r.Msg.GetRemoteId(), r.Msg.GetPath())
	if err != nil {
		if code, detail, ok := getOpenErrorCode(err); ok {
			return connect.NewResponse(&v1.OpenRemoteVaultResponse{Error: code, Detail: detail, Params: errorparams.GetParams(err)}), nil
		}
		if answered, ok := errors.AsType[*connect.Error](err); ok {
			return nil, answered
		}
		return nil, rpcerror.NewInternalError(err)
	}
	return connect.NewResponse(&v1.OpenRemoteVaultResponse{VaultId: string(id)}), nil
}

// RemoveVaultCopy removes from this device the vault a remote vault is connected to. A refusal is answered in the
// response with its reason, and the vault stays.
func (h *Handler) RemoveVaultCopy(
	ctx context.Context, r *connect.Request[v1.RemoveVaultCopyRequest],
) (*connect.Response[v1.RemoveVaultCopyResponse], error) {
	err := h.remove.Execute(ctx, r.Msg.GetVaultId(), h.window.GetCurrentVault().ID)
	if err == nil {
		return connect.NewResponse(&v1.RemoveVaultCopyResponse{}), nil
	}
	if code, detail, ok := getRemoveErrorCode(err); ok {
		return connect.NewResponse(&v1.RemoveVaultCopyResponse{Error: code, Detail: detail, Params: errorparams.GetParams(err)}), nil
	}
	return nil, rpcerror.NewInternalError(err)
}

func getRemoveErrorCode(err error) (v1.ErrorCode, string, bool) {
	switch {
	case errors.Is(err, vaultdomain.ErrShowing):
		return v1.ErrorCode_ERROR_CODE_VAULT_CURRENT, err.Error(), true
	case errors.Is(err, vaultdomain.ErrLastVault):
		return v1.ErrorCode_ERROR_CODE_LAST_VAULT, err.Error(), true
	case errors.Is(err, vaultdomain.ErrUnknown), errors.Is(err, vaultdomain.ErrNoName):
		return v1.ErrorCode_ERROR_CODE_NOT_FOUND, err.Error(), true
	}
	return getOpenErrorCode(err)
}

func getOpenErrorCode(err error) (v1.ErrorCode, string, bool) {
	if answered, ok := errors.AsType[*connect.Error](err); ok {
		switch answered.Code() {
		case connect.CodeInvalidArgument:
			return v1.ErrorCode_ERROR_CODE_INVALID, answered.Message(), true
		case connect.CodeFailedPrecondition, connect.CodeUnavailable:
			return v1.ErrorCode_ERROR_CODE_UNAVAILABLE, answered.Message(), true
		default:
			return v1.ErrorCode_ERROR_CODE_UNSPECIFIED, "", false
		}
	}
	switch {
	case errors.Is(err, domain.ErrUnavailable):
		return v1.ErrorCode_ERROR_CODE_UNAVAILABLE, err.Error(), true
	case errors.Is(err, vaultdomain.ErrInvalidPath):
		return v1.ErrorCode_ERROR_CODE_INVALID, err.Error(), true
	case errors.Is(err, domain.ErrOverlaps):
		return v1.ErrorCode_ERROR_CODE_VAULT_OVERLAPS, err.Error(), true
	case errors.Is(err, vaultdomain.ErrUnreadable):
		return v1.ErrorCode_ERROR_CODE_UNREADABLE, err.Error(), true
	case errors.Is(err, vaultdomain.ErrCopy):
		return v1.ErrorCode_ERROR_CODE_VAULT_COPY, err.Error(), true
	}
	return v1.ErrorCode_ERROR_CODE_UNSPECIFIED, "", false
}

func newOpenError(err error) error {
	if answered, ok := errors.AsType[*connect.Error](err); ok {
		return answered
	}
	if errors.Is(err, domain.ErrUnavailable) {
		return connect.NewError(connect.CodeFailedPrecondition, err)
	}
	switch {
	case errors.Is(err, vaultdomain.ErrInvalidPath), errors.Is(err, domain.ErrOverlaps),
		errors.Is(err, vaultdomain.ErrUnreadable), errors.Is(err, vaultdomain.ErrCopy):
		return connect.NewError(connect.CodeInvalidArgument, err)
	}
	return rpcerror.NewInternalError(err)
}
