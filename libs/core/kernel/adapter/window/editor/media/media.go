// Package media serves a window's MediaService: where the bytes of a file of the shown vault, or of
// a plugin's store of it, are loaded from.
package media

import (
	"context"
	"errors"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/rpcerror"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/file"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// Vault names the vault the window shows. A window showing none returns a vault with no ID.
type Vault interface {
	GetCurrentVault() domain.Vault
}

// Handler serves MediaService.
type Handler struct {
	vault          Vault
	resolveAddress *file.ResolveAddress
}

// NewHandler is the handler of MediaService over the use cases that find a file.
func NewHandler(window Vault, resolve *file.ResolveAddress) *Handler {
	return &Handler{vault: window, resolveAddress: resolve}
}

// ResolveAddress returns the loopback address of the bytes of the file at the address and the media
// type for a player.
func (h *Handler) ResolveAddress(
	ctx context.Context, r *connect.Request[v1.ResolveAddressRequest],
) (*connect.Response[v1.ResolveAddressResponse], error) {
	showing := h.vault.GetCurrentVault()
	if showing.ID == "" {
		return nil, connect.NewError(connect.CodeFailedPrecondition, rpcerror.ErrNoVault)
	}
	resolved, err := h.resolveAddress.Execute(ctx, showing, r.Msg.GetAddress())
	switch {
	case errors.Is(err, file.ErrInvalidAddress):
		return nil, connect.NewError(connect.CodeInvalidArgument, err)
	case errors.Is(err, file.ErrNoPluginFiles):
		return nil, connect.NewError(connect.CodeUnavailable, err)
	case err != nil:
		return nil, rpcerror.NewListError(err)
	}
	return connect.NewResponse(&v1.ResolveAddressResponse{
		Src:       resolved.Src,
		MediaType: resolved.MediaType,
	}), nil
}
