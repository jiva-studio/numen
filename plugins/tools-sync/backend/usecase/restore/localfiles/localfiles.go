// Package localfiles reads the files of a vault on this device for a recovery: the hash of each file, taken from
// the list of the absent files for a file that is not downloaded, and the content of a file to send.
package localfiles

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	domainrestore "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

// Reader reads the files of the vaults of this device.
type Reader struct{ host ports.Host }

// NewReader returns the reader over the vaults of the host.
func NewReader(vaults ports.Host) *Reader { return &Reader{host: vaults} }

// ReadHashes returns the hash of each path that is a note of the vault, and the paths of the files that are not
// downloaded, whose hash the list of the absent files gives.
func (r *Reader) ReadHashes(ctx context.Context, id domain.VaultID, paths map[string]bool) (map[string]string, map[string]bool, error) {
	hashes := make(map[string]string, len(paths))
	absent := map[string]bool{}
	var listed map[string]string
	files := r.host.GetFiles(id)
	for path := range paths {
		stat, err := files.StatFile(ctx, path)
		if errors.Is(err, host.ErrNotExist) || errors.Is(err, host.ErrNotANote) {
			continue
		}
		if errors.Is(err, host.ErrFileAbsent) {
			absent[path] = true
			err = nil
			if listed == nil {
				listed, err = r.listAbsent(ctx, id)
			}
			stat.Hash = listed[path]
		}
		if err != nil {
			return nil, nil, err
		}
		hashes[path] = stat.Hash
	}
	return hashes, absent, nil
}

func (r *Reader) listAbsent(ctx context.Context, id domain.VaultID) (map[string]string, error) {
	files, err := r.host.GetAbsent(id).ListAbsentFiles(ctx)
	if err != nil {
		return nil, err
	}
	listed := make(map[string]string, len(files))
	for _, file := range files {
		listed[file.Path] = file.Hash
	}
	return listed, nil
}

// ReadFile returns the file of the action to send, with its content when it is small and its stat when it is not,
// and false when the file is not there.
func (r *Reader) ReadFile(ctx context.Context, id domain.VaultID, action domainrestore.Action) (transfer.File, bool, error) {
	files := r.host.GetFiles(id)
	stat, err := files.StatFile(ctx, action.Path)
	if errors.Is(err, host.ErrNotExist) || errors.Is(err, host.ErrNotANote) || errors.Is(err, host.ErrFileAbsent) {
		return transfer.File{}, false, nil
	}
	if err != nil {
		return transfer.File{}, false, err
	}
	file := transfer.File{
		FileID: action.FileID, ParentRev: action.ParentRev, ParentVersion: action.ParentVersion, Path: action.Path, Content: nil,
		ModifiedAt: stat.ModTime.UnixNano(), Stat: nil,
	}
	if stat.Size > note.SmallFileLimit {
		file.Stat = &stat
		return file, true, nil
	}
	content, _, err := files.Read(ctx, action.Path)
	if errors.Is(err, host.ErrNotExist) || errors.Is(err, host.ErrFileAbsent) {
		return transfer.File{}, false, nil
	}
	if err != nil {
		return transfer.File{}, false, err
	}
	file.Content = content
	return file, true, nil
}
