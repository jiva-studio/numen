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

// Reader reads the files of one vault.
type Reader struct {
	host   ports.Host
	id     domain.VaultID
	absent map[string]bool
	listed map[string]string
}

// NewReader returns the reader of the files of the vault.
func NewReader(vaults ports.Host, id domain.VaultID) *Reader {
	return &Reader{host: vaults, id: id, absent: map[string]bool{}, listed: nil}
}

// ReadHashes returns the hash of each path that is a note of the vault, and marks the paths of the files that are
// not downloaded as absent.
func (r *Reader) ReadHashes(ctx context.Context, paths map[string]bool) (map[string]string, error) {
	hashes := make(map[string]string, len(paths))
	files := r.host.GetFiles(r.id)
	for path := range paths {
		stat, err := files.StatFile(ctx, path)
		if errors.Is(err, host.ErrNotExist) || errors.Is(err, host.ErrNotANote) {
			continue
		}
		if errors.Is(err, host.ErrFileAbsent) {
			r.absent[path] = true
			stat.Hash, err = r.getListedHash(ctx, path)
		}
		if err != nil {
			return nil, err
		}
		hashes[path] = stat.Hash
	}
	return hashes, nil
}

func (r *Reader) getListedHash(ctx context.Context, path string) (string, error) {
	if r.listed == nil {
		files, err := r.host.GetAbsent(r.id).ListAbsentFiles(ctx)
		if err != nil {
			return "", err
		}
		r.listed = make(map[string]string, len(files))
		for _, file := range files {
			r.listed[file.Path] = file.Hash
		}
	}
	return r.listed[path], nil
}

// IsAbsent reports whether ReadHashes found the file of the path not downloaded.
func (r *Reader) IsAbsent(path string) bool { return r.absent[path] }

// ReadFile returns the file of the action to send, with its content when it is small and its stat when it is not,
// and false when the file is not there.
func (r *Reader) ReadFile(ctx context.Context, action domainrestore.Action) (transfer.File, bool, error) {
	files := r.host.GetFiles(r.id)
	stat, err := files.StatFile(ctx, action.Path)
	if errors.Is(err, host.ErrNotExist) || errors.Is(err, host.ErrNotANote) || errors.Is(err, host.ErrFileAbsent) {
		return transfer.File{}, false, nil
	}
	if err != nil {
		return transfer.File{}, false, err
	}
	file := transfer.File{FileID: action.FileID, ParentRev: action.ParentRev, ParentVersion: action.ParentVersion, Path: action.Path, Content: nil, ModifiedAt: stat.ModTime.UnixNano(), Stat: nil}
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
