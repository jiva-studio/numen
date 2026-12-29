// Package history serves a window's HistoryService: the list of the changes of a vault, the restore of one change,
// the undo of a change set and the watch of the changes from elsewhere.
package history

import (
	"context"
	"errors"

	"connectrpc.com/connect"

	historydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/history"
	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/rpcerror"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/watchstream"
	historyusecase "github.com/jiva-studio/numen/libs/core/kernel/usecase/history"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/note"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

// Handler serves HistoryService over the history of the vaults.
type Handler struct {
	list    *historyusecase.ListChanges
	restore *note.RestoreChange
	undo    *note.UndoVaultChangeSet
	changes Changes
}

// Changes counts the changes of the history of each vault that did not come from a write on this device.
type Changes interface {
	// GetRevision returns the count of the vault and a channel that closes at the next change of any vault.
	GetRevision(vaultID domain.VaultID) (uint64, <-chan struct{})
}

// NewHandler serves the history of the vaults the core lists; a vault taken off the list keeps its history, which
// ListChanges still answers.
func NewHandler(
	list *historyusecase.ListChanges, restore *note.RestoreChange, undo *note.UndoVaultChangeSet, changes Changes,
) *Handler {
	return &Handler{list: list, restore: restore, undo: undo, changes: changes}
}

// WatchChanges sends the count of the changes of the vault the request names at once, on every change and again
// every watchstream.ResendInterval, until the client disconnects, which a failed write reports.
func (h *Handler) WatchChanges(
	ctx context.Context, r *connect.Request[v1.WatchChangesRequest], out *connect.ServerStream[v1.WatchChangesResponse],
) error {
	vaultID := domain.VaultID(r.Msg.GetVaultId())
	run := func(ctx context.Context, send func(*v1.WatchChangesResponse) error) error {
		return h.sendChanges(ctx, vaultID, send)
	}
	return watchstream.RunWatch(ctx, out, watchstream.ResendInterval, watchstream.GetLastOrEmpty, run)
}

func (h *Handler) sendChanges(
	ctx context.Context, vaultID domain.VaultID, send func(*v1.WatchChangesResponse) error,
) error {
	var sent uint64
	for isFirst := true; ; isFirst = false {
		revision, changed := h.changes.GetRevision(vaultID)
		if isFirst || revision != sent {
			if err := send(&v1.WatchChangesResponse{Revision: revision}); err != nil {
				return err
			}
			sent = revision
		}
		select {
		case <-ctx.Done():
			return nil
		case <-changed:
		}
	}
}

func getSource(source v1.HistorySource) (historydomain.Source, bool) {
	switch source {
	case v1.HistorySource_HISTORY_SOURCE_UNSPECIFIED:
		return historydomain.SourceAll, true
	case v1.HistorySource_HISTORY_SOURCE_PERSON:
		return historydomain.SourcePerson, true
	case v1.HistorySource_HISTORY_SOURCE_AGENT:
		return historydomain.SourceAgent, true
	case v1.HistorySource_HISTORY_SOURCE_PLUGIN:
		return historydomain.SourcePlugin, true
	}
	return historydomain.SourceAll, false
}

// ListChanges answers the page of changes of the vault the request keeps. A source the core does not know answers
// ERROR_CODE_INVALID.
func (h *Handler) ListChanges(ctx context.Context, r *connect.Request[v1.ListChangesRequest]) (*connect.Response[v1.ListChangesResponse], error) {
	source, ok := getSource(r.Msg.GetSource())
	if !ok {
		return connect.NewResponse(&v1.ListChangesResponse{Error: v1.ErrorCode_ERROR_CODE_INVALID}), nil
	}
	entries, err := h.list.Execute(ctx, domain.VaultID(r.Msg.GetVaultId()), historydomain.Query{
		Before: historydomain.EntryID(r.Msg.GetBefore()), Limit: int(r.Msg.GetLimit()), Path: r.Msg.GetPath(),
		Source: source, Caller: r.Msg.GetCaller(),
	})
	if err != nil {
		return nil, rpcerror.NewInternalError(err)
	}
	changes := make([]*v1.HistoryChange, 0, len(entries))
	for _, one := range entries {
		e := one.Entry
		changes = append(changes, &v1.HistoryChange{
			Id: int64(e.ID), TimeUnixMs: e.Time.UnixMilli(), Kind: string(e.Kind), Path: e.Path, PathBefore: e.PathBefore,
			Caller: e.Caller, ChangeSet: e.ChangeSet, CallerName: one.CallerName,
			RevertsChangeSet: e.RevertsChangeSet, IsReverted: e.IsReverted,
		})
	}
	return connect.NewResponse(&v1.ListChangesResponse{Changes: changes}), nil
}

// RestoreChange restores the state of a file before the change the request names, and answers why it did not.
func (h *Handler) RestoreChange(ctx context.Context, r *connect.Request[v1.RestoreChangeRequest]) (*connect.Response[v1.RestoreChangeResponse], error) {
	err := h.restore.Execute(ctx, domain.VaultID(r.Msg.GetVaultId()), historydomain.EntryID(r.Msg.GetId()))
	if err == nil {
		return connect.NewResponse(&v1.RestoreChangeResponse{}), nil
	}
	code, ok := getRestoreRefusal(err)
	if !ok {
		return nil, rpcerror.NewInternalError(err)
	}
	return connect.NewResponse(&v1.RestoreChangeResponse{Error: code}), nil
}

func getRestoreRefusal(err error) (v1.ErrorCode, bool) {
	switch {
	case errors.Is(err, historydomain.ErrChangedSince), errors.Is(err, edit.ErrStale):
		return v1.ErrorCode_ERROR_CODE_CHANGED, true
	case errors.Is(err, historydomain.ErrContentNotKept):
		return v1.ErrorCode_ERROR_CODE_UNREADABLE, true
	case errors.Is(err, vaultdomain.ErrAlreadyExists):
		return v1.ErrorCode_ERROR_CODE_ALREADY_EXISTS, true
	case errors.Is(err, historydomain.ErrEntryNotFound), errors.Is(err, vaultdomain.ErrUnknown), errors.Is(err, edit.ErrNotExist):
		return v1.ErrorCode_ERROR_CODE_NOT_FOUND, true
	}
	return v1.ErrorCode_ERROR_CODE_UNSPECIFIED, false
}

// UndoChangeSet undoes the change set the request names in its vault. A vault not on the list answers ERROR_CODE_NOT_FOUND, and a
// request that names no change set ERROR_CODE_INVALID.
func (h *Handler) UndoChangeSet(
	ctx context.Context, r *connect.Request[v1.UndoChangeSetRequest],
) (*connect.Response[v1.UndoChangeSetResponse], error) {
	res, err := h.undo.Execute(ctx, domain.VaultID(r.Msg.GetVaultId()), r.Msg.GetChangeSet())
	if errors.Is(err, historydomain.ErrNoChangeSet) {
		return connect.NewResponse(&v1.UndoChangeSetResponse{Error: v1.ErrorCode_ERROR_CODE_INVALID}), nil
	}
	if errors.Is(err, vaultdomain.ErrUnknown) {
		return connect.NewResponse(&v1.UndoChangeSetResponse{Error: v1.ErrorCode_ERROR_CODE_NOT_FOUND}), nil
	}
	if err != nil {
		return nil, rpcerror.NewInternalError(err)
	}
	return connect.NewResponse(&v1.UndoChangeSetResponse{Undone: res.Undone, Kept: res.Kept}), nil
}
