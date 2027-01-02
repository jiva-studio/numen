package file

import (
	"context"
	"errors"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/window"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/rpcerror"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/file"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

// Attachments reads and creates whole files of the vault as bytes.
type Attachments struct {
	vault       Vault
	read        *file.ReadAttachment
	create      *file.CreateAttachment
	reportIndex func(isOutdated bool, err error)
}

func NewAttachments(
	window Vault, read *file.ReadAttachment, create *file.CreateAttachment, reportIndex func(isOutdated bool, err error),
) *Attachments {
	return &Attachments{vault: window, read: read, create: create, reportIndex: reportIndex}
}

func (h *Attachments) ReadFileBytes(
	ctx context.Context, r *connect.Request[v1.ReadFileBytesRequest],
) (*connect.Response[v1.ReadFileBytesResponse], error) {
	shownVault, err := getShownVault(h.vault)
	if err != nil {
		return nil, err
	}
	content, err := h.read.Execute(ctx, shownVault, r.Msg.GetPath())
	if err != nil {
		code, ok := getFileErrorCode(err)
		if failure, known := getDownloadError(err); !ok && known {
			code, ok = failure.code, true
		}
		if !ok {
			return nil, rpcerror.NewInternalError(err)
		}
		return connect.NewResponse(&v1.ReadFileBytesResponse{Error: code}), nil
	}
	return connect.NewResponse(&v1.ReadFileBytesResponse{Content: content}), nil
}

func (h *Attachments) CreateFileBytes(
	ctx context.Context, r *connect.Request[v1.CreateFileBytesRequest],
) (*connect.Response[v1.CreateFileBytesResponse], error) {
	shownVault, err := getShownVault(h.vault)
	if err != nil {
		return nil, err
	}
	err = h.create.Execute(ctx, shownVault, r.Msg.GetPath(), r.Msg.GetContent())
	isOutdated := errors.Is(err, edit.ErrIndexOutdated)
	h.reportIndex(isOutdated, err)
	if err == nil || isOutdated {
		return connect.NewResponse(&v1.CreateFileBytesResponse{IsIndexOutdated: isOutdated}), nil
	}
	if errors.Is(err, window.ErrClosing) {
		return nil, connect.NewError(connect.CodeUnavailable, errClosing)
	}
	code, ok := getFileErrorCode(err)
	if !ok {
		return nil, rpcerror.NewInternalError(err)
	}
	return connect.NewResponse(&v1.CreateFileBytesResponse{Error: code}), nil
}
