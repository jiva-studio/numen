package file

import (
	"context"
	"errors"
	"io/fs"
	"time"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	windowdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/window"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/file"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/indexing"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// Texts reads and writes whole text files of the vault, notes or not.
type Texts struct {
	vault Vault
	files textFiles
}

type textFiles struct {
	read            *file.ReadText
	write           *file.WriteFile
	isIndexOutdated func(error) bool
	wake            indexing.WriteWake
}

// NewTexts is the part of FileService that reads and writes whole text files. isIndexOutdated tells a
// write the index did not follow; wake is notified of every write that reached the vault, and may be nil.
func NewTexts(
	window Vault, read *file.ReadText, write *file.WriteFile, isIndexOutdated func(error) bool, wake indexing.WriteWake,
) *Texts {
	return &Texts{vault: window, files: textFiles{read: read, write: write, isIndexOutdated: isIndexOutdated, wake: wake}}
}

// ReadTextFile reads the file at the path as text, with its stat.
func (h *Texts) ReadTextFile(
	ctx context.Context, r *connect.Request[v1.ReadTextFileRequest],
) (*connect.Response[v1.ReadTextFileResponse], error) {
	showing, err := getShownVault(h.vault)
	if err != nil {
		return nil, err
	}
	read, err := h.files.read.Execute(ctx, showing, r.Msg.GetPath())
	if err != nil {
		reason, ok := getTextErrorCode(err)
		if !ok {
			return nil, wire.NewInternalError(err)
		}
		return connect.NewResponse(&v1.ReadTextFileResponse{Error: reason}), nil
	}
	return connect.NewResponse(&v1.ReadTextFileResponse{
		Text: string(read.Content), FileStat: convertFileStatToWire(read.Stat),
	}), nil
}

// WriteTextFile replaces the file at the path with the text, if it still has the hash of the baseline.
func (h *Texts) WriteTextFile(
	ctx context.Context, r *connect.Request[v1.WriteTextFileRequest],
) (*connect.Response[v1.WriteTextFileResponse], error) {
	showing, err := getShownVault(h.vault)
	if err != nil {
		return nil, err
	}
	written, err := h.files.write.Execute(
		ctx, showing, r.Msg.GetPath(), []byte(r.Msg.GetText()), convertFileStatFromWire(r.Msg.GetBaseline()),
	)
	if errors.Is(err, windowdomain.ErrClosing) {
		return nil, connect.NewError(connect.CodeUnavailable, errClosing)
	}
	isIndexOutdated := h.files.isIndexOutdated(err)
	h.files.wake.ReportWrites(showing.ID, err)
	// A write the index did not follow is on disk, so its stat is what the next write compares.
	if err == nil || isIndexOutdated {
		return connect.NewResponse(&v1.WriteTextFileResponse{
			FileStat: convertFileStatToWire(written), IsIndexOutdated: isIndexOutdated,
		}), nil
	}
	reason, ok := getTextErrorCode(err)
	if !ok {
		return nil, wire.NewInternalError(err)
	}
	return connect.NewResponse(&v1.WriteTextFileResponse{Error: reason}), nil
}

func getTextErrorCode(err error) (v1.ErrorCode, bool) {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return v1.ErrorCode_ERROR_CODE_NOT_FOUND, true
	case errors.Is(err, vault.ErrNotText):
		return v1.ErrorCode_ERROR_CODE_NOT_TEXT, true
	case errors.Is(err, vault.ErrOutside):
		return v1.ErrorCode_ERROR_CODE_OUTSIDE_VAULT, true
	default:
		return wire.GetErrorCode(err)
	}
}

func convertFileStatToWire(stat domain.FileStat) *v1.FileStat {
	if stat.IsZero() {
		return nil
	}
	var mtime int64
	if !stat.ModTime.IsZero() {
		mtime = stat.ModTime.UnixNano()
	}
	return &v1.FileStat{Path: stat.Path, Size: stat.Size, Mtime: mtime, Hash: stat.Hash, Version: stat.Version}
}

func convertFileStatFromWire(stat *v1.FileStat) domain.FileStat {
	if stat == nil {
		return domain.FileStat{}
	}
	var modTime time.Time
	if stat.GetMtime() != 0 {
		modTime = time.Unix(0, stat.GetMtime())
	}
	return domain.FileStat{
		Path: stat.GetPath(), Size: stat.GetSize(), ModTime: modTime, Hash: stat.GetHash(), Version: stat.GetVersion(),
	}
}
