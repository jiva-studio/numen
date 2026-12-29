package vault

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"time"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/rpcerror"
)

func answer(ctx context.Context, err error) (v1.ErrorCode, error) {
	if err == nil {
		return v1.ErrorCode_ERROR_CODE_UNSPECIFIED, nil
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return 0, connect.NewError(connect.CodeCanceled, ctxErr)
	}
	if code, ok := getErrorCode(err); ok {
		return code, nil
	}
	return 0, connect.NewError(connect.CodeInternal, err)
}

func getErrorCode(err error) (v1.ErrorCode, bool) {
	for _, entry := range getErrorEntries() {
		if errors.Is(err, entry.err) {
			return entry.code, true
		}
	}
	return 0, false
}

func getNoteErrorCode(err error) (v1.ErrorCode, bool) {
	if code, ok := getErrorCode(err); ok {
		return code, true
	}
	return rpcerror.GetErrorCode(err)
}

// errorEntry is an error of the core and the code a vault call answers it with.
type errorEntry struct {
	err  error
	code v1.ErrorCode
}

func getErrorEntries() []errorEntry {
	return []errorEntry{
		{plugin.ErrNoVault, v1.ErrorCode_ERROR_CODE_NO_VAULT},
		{vaultdomain.ErrOutside, v1.ErrorCode_ERROR_CODE_OUTSIDE_VAULT},
		{edit.ErrStale, v1.ErrorCode_ERROR_CODE_CONFLICT},
		{vaultdomain.ErrAlreadyExists, v1.ErrorCode_ERROR_CODE_ALREADY_EXISTS},
		{vaultdomain.ErrLockedByAnother, v1.ErrorCode_ERROR_CODE_LOCKED},
		{vaultdomain.ErrReadOnly, v1.ErrorCode_ERROR_CODE_READ_ONLY},
		{edit.ErrIsFolder, v1.ErrorCode_ERROR_CODE_IS_FOLDER},
		{edit.ErrNotANote, v1.ErrorCode_ERROR_CODE_NOT_A_NOTE},
		{fs.ErrNotExist, v1.ErrorCode_ERROR_CODE_NOT_FOUND},
		{plugin.ErrNotText, v1.ErrorCode_ERROR_CODE_NOT_TEXT},
		{plugin.ErrHashMismatch, v1.ErrorCode_ERROR_CODE_HASH_MISMATCH},
		{plugin.ErrInvalidRange, v1.ErrorCode_ERROR_CODE_INVALID_RANGE},
		{vaultdomain.ErrFileAbsent, v1.ErrorCode_ERROR_CODE_FILE_ABSENT},
		{vaultdomain.ErrFilePresent, v1.ErrorCode_ERROR_CODE_FILE_PRESENT},
		{vaultdomain.ErrChanged, v1.ErrorCode_ERROR_CODE_CHANGED},
	}
}

const noVault = v1.ErrorCode_ERROR_CODE_NO_VAULT

func writeFileStat(f domain.FileStat) *v1.FileStat {
	return &v1.FileStat{
		Path: f.Path, Size: f.Size, Mtime: f.ModTime.UnixNano(), IsNote: f.Kind == domain.KindNote,
		Hash: f.Hash, Version: f.Version,
	}
}

func readFileStat(f *v1.FileStat) domain.FileStat {
	if f == nil {
		return domain.FileStat{}
	}
	return domain.FileStat{
		Path: f.GetPath(), Kind: readKind(f), Size: f.GetSize(), ModTime: time.Unix(0, f.GetMtime()),
		Hash: f.GetHash(), Version: f.GetVersion(),
	}
}

func readKind(f *v1.FileStat) domain.SourceKind {
	switch {
	case f.GetIsNote():
		return domain.KindNote
	case f.GetPath() == "":
		return ""
	default:
		return domain.KindFile
	}
}

func (e *filesCalls) GetHostVault(
	_ context.Context, req *connect.Request[v1.GetHostVaultRequest],
) (*connect.Response[v1.GetHostVaultResponse], error) {
	vault, err := e.begin(req.Header())
	if err != nil {
		return nil, err
	}
	if vault == nil {
		return connect.NewResponse(&v1.GetHostVaultResponse{Error: noVault}), nil
	}
	v, showing := vault.Switch.GetVault()
	if !showing {
		return connect.NewResponse(&v1.GetHostVaultResponse{Error: noVault}), nil
	}
	return connect.NewResponse(&v1.GetHostVaultResponse{Path: v.Path, Id: string(v.ID), Name: v.Name}), nil
}

func (e *filesCalls) IndexVault(
	ctx context.Context, req *connect.Request[v1.IndexVaultRequest],
) (*connect.Response[v1.IndexVaultResponse], error) {
	return serve(ctx, e.calls, req,
		func(code v1.ErrorCode) *v1.IndexVaultResponse {
			return &v1.IndexVaultResponse{Error: code}
		},
		func(vault *Access) (*v1.IndexVaultResponse, error) {
			state, err := vault.Switch.EnsureIndexed(ctx)
			if err != nil {
				return nil, err
			}
			out := &v1.IndexVaultResponse{Reason: state.Reason}
			switch state.Status {
			case plugin.Indexed:
				out.State = v1.HostIndexState_HOST_INDEX_STATE_INDEXED
			case plugin.Indexing:
				out.State = v1.HostIndexState_HOST_INDEX_STATE_INDEXING
			case plugin.IndexFailed:
				out.State = v1.HostIndexState_HOST_INDEX_STATE_FAILED
			}
			return out, nil
		})
}

func (e *filesCalls) StatFile(
	ctx context.Context, req *connect.Request[v1.StatFileRequest],
) (*connect.Response[v1.StatFileResponse], error) {
	return serve(ctx, e.calls, req,
		func(code v1.ErrorCode) *v1.StatFileResponse { return &v1.StatFileResponse{Error: code} },
		func(vault *Access) (*v1.StatFileResponse, error) {
			pos, err := vault.Files.StatFile(ctx, req.Msg.GetPath())
			if err != nil {
				return nil, err
			}
			return &v1.StatFileResponse{Stat: writeFileStat(pos)}, nil
		})
}

func (e *filesCalls) ReadFile(
	ctx context.Context, req *connect.Request[v1.ReadFileRequest],
) (*connect.Response[v1.ReadFileResponse], error) {
	return serve(ctx, e.calls, req,
		func(code v1.ErrorCode) *v1.ReadFileResponse { return &v1.ReadFileResponse{Error: code} },
		func(vault *Access) (*v1.ReadFileResponse, error) {
			if req.Msg.Length != nil {
				return serveFileRange(ctx, vault.Files, req.Msg)
			}
			content, pos, err := vault.Files.Read(ctx, req.Msg.GetPath())
			if err != nil {
				return nil, err
			}
			return &v1.ReadFileResponse{Content: content, Stat: writeFileStat(pos)}, nil
		})
}

func (e *filesCalls) WriteFile(
	ctx context.Context, req *connect.Request[v1.WriteFileRequest],
) (*connect.Response[v1.WriteFileResponse], error) {
	return serve(ctx, e.calls, req,
		func(code v1.ErrorCode) *v1.WriteFileResponse { return &v1.WriteFileResponse{Error: code} },
		func(vault *Access) (*v1.WriteFileResponse, error) {
			pos, err := vault.Writer.WriteFile(ctx, req.Msg.GetPath(), req.Msg.GetContent(), readFileStat(req.Msg.GetBaseline()))
			if err != nil {
				return nil, err
			}
			return &v1.WriteFileResponse{Stat: writeFileStat(pos)}, nil
		})
}

func (e *filesCalls) CreateFile(
	ctx context.Context, req *connect.Request[v1.CreateFileRequest],
) (*connect.Response[v1.CreateFileResponse], error) {
	return serve(ctx, e.calls, req,
		func(code v1.ErrorCode) *v1.CreateFileResponse { return &v1.CreateFileResponse{Error: code} },
		func(vault *Access) (*v1.CreateFileResponse, error) {
			return &v1.CreateFileResponse{}, vault.Writer.CreateFile(ctx, req.Msg.GetPath(), req.Msg.GetContent())
		})
}

func (e *filesCalls) LockVault(
	ctx context.Context, req *connect.Request[v1.LockVaultRequest],
) (*connect.Response[v1.LockVaultResponse], error) {
	pluginID, vault, err := e.beginAs(req.Header())
	if err != nil {
		return nil, err
	}
	if vault == nil {
		return connect.NewResponse(&v1.LockVaultResponse{Error: noVault}), nil
	}
	v, showing := vault.Switch.GetVault()
	locks := e.getLocks()
	if !showing || locks == nil {
		return connect.NewResponse(&v1.LockVaultResponse{Error: noVault}), nil
	}
	id, err := locks.Execute(ctx, pluginID, v)
	if err != nil {
		code, failure := answer(ctx, err)
		if failure != nil {
			return nil, failure
		}
		return connect.NewResponse(&v1.LockVaultResponse{Error: code}), nil
	}
	return connect.NewResponse(&v1.LockVaultResponse{Lock: id}), nil
}

func (e *filesCalls) getLocks() Locks {
	if base := e.source.GetPluginVault(); base != nil {
		return base.Locks
	}
	return nil
}

func (e *filesCalls) UnlockVault(
	_ context.Context, req *connect.Request[v1.UnlockVaultRequest],
) (*connect.Response[v1.UnlockVaultResponse], error) {
	pluginID, _, err := e.beginAs(req.Header())
	if err != nil {
		return nil, err
	}
	if locks := e.getLocks(); locks != nil {
		locks.Release(pluginID, req.Msg.GetLock())
	}
	return connect.NewResponse(&v1.UnlockVaultResponse{}), nil
}

func (e *filesCalls) ScanFiles(
	ctx context.Context, req *connect.Request[v1.ScanFilesRequest],
) (*connect.Response[v1.ScanFilesResponse], error) {
	return serve(ctx, e.calls, req,
		func(code v1.ErrorCode) *v1.ScanFilesResponse { return &v1.ScanFilesResponse{Error: code} },
		func(vault *Access) (*v1.ScanFilesResponse, error) {
			return &v1.ScanFilesResponse{}, vault.Writer.ScanFiles(ctx, req.Msg.GetPaths())
		})
}

func serveFileRange(ctx context.Context, vault FileReader, req *v1.ReadFileRequest) (*v1.ReadFileResponse, error) {
	if req.GetStart() < 0 || req.GetLength() < 0 {
		return nil, connect.NewError(connect.CodeInvalidArgument,
			fmt.Errorf("invalid range of %s: start %d and length %d must be >= 0", req.GetPath(), req.GetStart(), req.GetLength()))
	}
	read, err := vault.ReadRange(ctx, req.GetPath(), int(req.GetStart()), int(min(req.GetLength(), math.MaxInt32)))
	if err != nil {
		return nil, err
	}
	return &v1.ReadFileResponse{Content: []byte(read.Text), Stat: writeFileStat(read.Stat), Start: int64(read.Start)}, nil
}

func (e *filesCalls) ListVaultData(
	ctx context.Context, req *connect.Request[v1.ListVaultDataRequest],
) (*connect.Response[v1.ListVaultDataResponse], error) {
	return serve(ctx, e.calls, req,
		func(code v1.ErrorCode) *v1.ListVaultDataResponse { return &v1.ListVaultDataResponse{Error: code} },
		func(vault *Access) (*v1.ListVaultDataResponse, error) {
			if vault.Ranges == nil {
				return nil, plugin.ErrNoVault
			}
			listed, err := vault.Ranges.ListVaultData(ctx)
			if err != nil {
				return nil, err
			}
			out := &v1.ListVaultDataResponse{}
			for _, one := range listed {
				entry := &v1.VaultDataEntry{
					Owner: one.Entry.Owner, Id: one.Entry.ID, Mask: one.Entry.Mask,
					Titles: getEntryTexts(one.Entry, one.Entry.Title), Descriptions: getEntryTexts(one.Entry, one.Entry.Description),
				}
				for _, file := range one.Files {
					entry.Files = append(entry.Files, writeFileStat(file))
				}
				out.Entries = append(out.Entries, entry)
			}
			return out, nil
		})
}
