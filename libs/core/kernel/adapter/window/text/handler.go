// Package text serves a window's TextService: the live text of a file of the
// shown vault, and user edits of it, for plugin views.
package text

import (
	"context"
	"errors"
	"io/fs"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	textdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/text"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/rpcerror"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/textwire"
)

// FileText provides the live text of a file and records user edits of it.
type FileText interface {
	ReadLiveText(ctx context.Context, v domain.Vault, path string) (domain.VersionText, bool, error)
	CreateEdit(ctx context.Context, v domain.Vault, edit textdomain.Edit) (domain.TextVersion, error)
}

// VaultProvider names the vault the window shows. A window showing none returns a vault with no ID.
type VaultProvider interface {
	GetCurrentVault() domain.Vault
}

// Handler serves TextService over the shown vault.
type Handler struct {
	vaults VaultProvider
	text   FileText
}

// NewHandler is the handler over the text of the shown vault's files.
func NewHandler(vaults VaultProvider, text FileText) *Handler {
	return &Handler{vaults: vaults, text: text}
}

// ReadLiveText returns the live version of the file and its segments.
func (h *Handler) ReadLiveText(
	ctx context.Context, r *connect.Request[v1.ReadLiveTextRequest],
) (*connect.Response[v1.ReadLiveTextResponse], error) {
	v := h.vaults.GetCurrentVault()
	if v.ID == "" {
		return connect.NewResponse(&v1.ReadLiveTextResponse{}), nil
	}
	text, ok, err := h.text.ReadLiveText(ctx, v, r.Msg.GetPath())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, connect.NewError(connect.CodeNotFound, err)
	}
	if err != nil {
		return nil, rpcerror.NewInternalError(err)
	}
	if !ok {
		return connect.NewResponse(&v1.ReadLiveTextResponse{}), nil
	}
	return connect.NewResponse(&v1.ReadLiveTextResponse{
		Version: textwire.WriteVersion(text.Version()), Segments: textwire.WriteSegments(text.GetSegments()),
	}), nil
}

// CreateTextEdit records a user edit as a new version in the folder of the
// plugin named in the request.
func (h *Handler) CreateTextEdit(
	ctx context.Context, r *connect.Request[v1.CreateTextEditRequest],
) (*connect.Response[v1.CreateTextEditResponse], error) {
	v := h.vaults.GetCurrentVault()
	if v.ID == "" {
		return nil, connect.NewError(connect.CodeFailedPrecondition, rpcerror.ErrNoVault)
	}
	version, err := h.text.CreateEdit(ctx, v, textdomain.Edit{
		PluginID: r.Msg.GetPluginId(), Path: r.Msg.GetPath(), Source: domain.TextVersionID(r.Msg.GetSourceVersionId()),
		Segments: textwire.ReadSegments(r.Msg.GetSegments()),
	})
	switch {
	case err == nil:
		return connect.NewResponse(&v1.CreateTextEditResponse{Version: textwire.WriteVersion(version)}), nil
	case errors.Is(err, textdomain.ErrNoText):
		return connect.NewResponse(&v1.CreateTextEditResponse{Error: v1.ErrorCode_ERROR_CODE_NOT_FOUND}), nil
	case errors.Is(err, textdomain.ErrInvalidVersion):
		return connect.NewResponse(&v1.CreateTextEditResponse{Error: v1.ErrorCode_ERROR_CODE_INVALID}), nil
	}
	return nil, rpcerror.NewInternalError(err)
}
