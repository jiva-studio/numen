// Package history serves a window's HistoryService: the undo of an agent run.
package history

import (
	"context"
	"errors"

	"connectrpc.com/connect"

	historydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/history"
	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/rpcerror"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/note"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

// Handler serves HistoryService over the undo of a run.
type Handler struct {
	undo *note.UndoVaultRun
}

// NewHandler returns the handler over the undo of a run in a vault of the list.
func NewHandler(undo *note.UndoVaultRun) *Handler {
	return &Handler{undo: undo}
}

// UndoRun undoes the run the request names in its vault. A vault not on the list answers ERROR_CODE_NOT_FOUND, and a
// request that names no run ERROR_CODE_INVALID.
func (h *Handler) UndoRun(ctx context.Context, r *connect.Request[v1.UndoRunRequest]) (*connect.Response[v1.UndoRunResponse], error) {
	res, err := h.undo.Execute(ctx, domain.VaultID(r.Msg.GetVaultId()), r.Msg.GetRun())
	if errors.Is(err, historydomain.ErrNoRun) {
		return connect.NewResponse(&v1.UndoRunResponse{Error: v1.ErrorCode_ERROR_CODE_INVALID}), nil
	}
	if errors.Is(err, vaultdomain.ErrUnknown) {
		return connect.NewResponse(&v1.UndoRunResponse{Error: v1.ErrorCode_ERROR_CODE_NOT_FOUND}), nil
	}
	if err != nil {
		return nil, rpcerror.NewInternalError(err)
	}
	return connect.NewResponse(&v1.UndoRunResponse{Undone: res.Undone, Kept: res.Kept}), nil
}
