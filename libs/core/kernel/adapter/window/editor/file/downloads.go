package file

import (
	"context"
	"errors"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/shared/protocol/errorparams"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"

	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/rpcerror"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/file"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// Downloads fills the absent files of the vault and takes their bytes off the device again, by the file
// provider.
type Downloads struct {
	vault    Vault
	fetch    *file.FetchFile
	drop     *file.DropDownload
	progress *file.GetDownloadProgress
}

// NewDownloads is the part of FileService that fills and drops the files the provider keeps.
func NewDownloads(
	window Vault, fetch *file.FetchFile, drop *file.DropDownload, progress *file.GetDownloadProgress,
) *Downloads {
	return &Downloads{vault: window, fetch: fetch, drop: drop, progress: progress}
}

// FetchFile fills the absent file at the path.
func (h *Downloads) FetchFile(
	ctx context.Context, r *connect.Request[v1.FetchFileRequest],
) (*connect.Response[v1.FetchFileResponse], error) {
	showing, err := getShownVault(h.vault)
	if err != nil {
		return nil, err
	}
	if err := h.fetch.Execute(ctx, showing, r.Msg.GetPath()); err != nil {
		if failure, ok := getDownloadError(err); ok {
			return connect.NewResponse(&v1.FetchFileResponse{
				Error:            failure.code,
				Detail:           failure.detail,
				UnmetRequirement: failure.unmetRequirement,
				Params:           errorparams.GetParams(err),
			}), nil
		}
		return nil, newDownloadError(err)
	}
	return connect.NewResponse(&v1.FetchFileResponse{}), nil
}

// DropDownload takes the bytes of the file at the path off the device.
func (h *Downloads) DropDownload(
	ctx context.Context, r *connect.Request[v1.DropDownloadRequest],
) (*connect.Response[v1.DropDownloadResponse], error) {
	showing, err := getShownVault(h.vault)
	if err != nil {
		return nil, err
	}
	if err := h.drop.Execute(ctx, showing, r.Msg.GetPath()); err != nil {
		if failure, ok := getDownloadError(err); ok {
			return connect.NewResponse(&v1.DropDownloadResponse{
				Error:            failure.code,
				Detail:           failure.detail,
				UnmetRequirement: failure.unmetRequirement,
				Params:           errorparams.GetParams(err),
			}), nil
		}
		return nil, newDownloadError(err)
	}
	return connect.NewResponse(&v1.DropDownloadResponse{}), nil
}

// GetDownloadProgress says how far the download of the file at the path has come. It is not known when no
// plugin provides files or the provider runs no download of the file.
func (h *Downloads) GetDownloadProgress(
	ctx context.Context, r *connect.Request[v1.GetDownloadProgressRequest],
) (*connect.Response[v1.GetDownloadProgressResponse], error) {
	showing, err := getShownVault(h.vault)
	if err != nil {
		return nil, err
	}
	progress, err := h.progress.Execute(ctx, showing, r.Msg.GetPath())
	if errors.Is(err, domain.ErrUnavailable) {
		return connect.NewResponse(&v1.GetDownloadProgressResponse{}), nil
	}
	if err != nil {
		return nil, newDownloadError(err)
	}
	return connect.NewResponse(&v1.GetDownloadProgressResponse{
		IsKnown: progress.IsKnown, BytesDone: progress.BytesDone, BytesTotal: progress.BytesTotal,
	}), nil
}

// interruptedError is what the person reads when a download stops: a sentence, which an error string may not be.
type interruptedError struct{}

func (interruptedError) Error() string { return "The download was interrupted. Try again." }

var errDownloadInterrupted error = interruptedError{}

type downloadError struct {
	code             v1.ErrorCode
	detail           string
	unmetRequirement string
}

func getDownloadError(err error) (downloadError, bool) {
	if answered, ok := errors.AsType[*connect.Error](err); ok {
		if isInterruption(answered.Code()) {
			return downloadError{}, false
		}
		switch answered.Code() {
		case connect.CodeNotFound:
			return downloadError{code: v1.ErrorCode_ERROR_CODE_NOT_FOUND, detail: answered.Message()}, true
		case connect.CodeInvalidArgument:
			return downloadError{code: v1.ErrorCode_ERROR_CODE_INVALID, detail: answered.Message()}, true
		case connect.CodeAlreadyExists:
			return downloadError{code: v1.ErrorCode_ERROR_CODE_ALREADY_EXISTS, detail: answered.Message()}, true
		case connect.CodeFailedPrecondition, connect.CodeUnavailable:
			return downloadError{code: v1.ErrorCode_ERROR_CODE_UNAVAILABLE, detail: answered.Message()}, true
		default:
			return downloadError{}, false
		}
	}
	if unavailable, ok := errors.AsType[*plugindomain.UnavailableError](err); ok && unavailable.Reason == plugindomain.RequirementUnmet {
		return downloadError{
			code:             v1.ErrorCode_ERROR_CODE_UNAVAILABLE,
			detail:           err.Error(),
			unmetRequirement: unavailable.Requirement,
		}, true
	}
	if errors.Is(err, domain.ErrUnavailable) {
		return downloadError{code: v1.ErrorCode_ERROR_CODE_UNAVAILABLE, detail: err.Error()}, true
	}
	return downloadError{}, false
}

func newDownloadError(err error) error {
	if answered, ok := errors.AsType[*connect.Error](err); ok {
		if isInterruption(answered.Code()) {
			return connect.NewError(connect.CodeUnavailable, errDownloadInterrupted)
		}
		return answered
	}
	if errors.Is(err, domain.ErrUnavailable) {
		return connect.NewError(connect.CodeFailedPrecondition, err)
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return connect.NewError(connect.CodeUnavailable, errDownloadInterrupted)
	}
	return rpcerror.NewInternalError(err)
}

func isInterruption(code connect.Code) bool {
	return code == connect.CodeUnknown || code == connect.CodeCanceled || code == connect.CodeDeadlineExceeded
}
