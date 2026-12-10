// Package adopt moves the record of a file to the head the server sent and clears the path the file had before.
package adopt

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

// Files reads and changes the files of the vault.
type Files interface {
	Read(ctx context.Context, filePath string) (transfer.LocalFile, error)
	Stat(ctx context.Context, filePath string) (domain.FileStat, error)
	Move(ctx context.Context, from, to string, baseline *domain.FileStat) error
	Remove(ctx context.Context, filePath string, baseline *domain.FileStat) error
}

// Adopter sets the records of the files of one remote vault.
type Adopter struct {
	crypto  ports.Crypto
	remote  []byte
	records *transfer.Table
	files   Files
}

// New returns the adopter of the records of the remote vault.
func New(crypto ports.Crypto, remote []byte, table *transfer.Table, files Files) *Adopter {
	return &Adopter{crypto: crypto, remote: remote, records: table, files: files}
}

// Adopt moves the record to the revision when the file already holds its content.
func (a *Adopter) Adopt(ctx context.Context, stored *note.StoredRevision, meta note.Meta, previous transfer.FileRecord, isKnown bool) error {
	record, err := a.MakeRecord(ctx, stored, meta, previous, isKnown)
	if err != nil {
		return err
	}
	return a.SetRecord(ctx, record, previous, isKnown)
}

// MakeRecord returns the record of the revision, with its key sealed for this device.
func (a *Adopter) MakeRecord(ctx context.Context, stored *note.StoredRevision, meta note.Meta, previous transfer.FileRecord, isKnown bool) (transfer.FileRecord, error) {
	rev := stored.Revision
	record := transfer.FileRecord{
		FileID: rev.FileID, Path: meta.Path, BaseHash: meta.Hash, HeadRev: stored.ID, Size: meta.Size, ModifiedAt: meta.MTime,
		Kind: meta.Kind, BlobID: rev.BlobID, BlobHash: rev.BlobHash, BlobSize: rev.BlobSize, SealedKey: nil,
		Version: rev.FileVersion, SentHash: "",
	}
	if isKnown && len(previous.SealedKey) > 0 && bytes.Equal(previous.BlobID, rev.BlobID) {
		record.SealedKey = previous.SealedKey
		return record, nil
	}
	sealed, err := a.crypto.SealData(ctx, note.GetRecordKeyContext(a.remote, rev.FileID), meta.Key)
	if err != nil {
		return transfer.FileRecord{}, fmt.Errorf("seal the key of a revision: %w", err)
	}
	record.SealedKey = sealed
	return record, nil
}

// SetRecord keeps the record, and removes the file at the previous path when the file moved and changed.
func (a *Adopter) SetRecord(ctx context.Context, record, previous transfer.FileRecord, isKnown bool) error {
	if isKnown && previous.Path != record.Path &&
		(previous.BaseHash != record.BaseHash || !bytes.Equal(previous.BlobID, record.BlobID)) {
		localPath, err := a.replacePreviousPath(ctx, previous, record.Path)
		if err != nil {
			return err
		}
		record.Path = localPath
	}
	a.records.Set(record)
	return nil
}

func (a *Adopter) replacePreviousPath(ctx context.Context, previous transfer.FileRecord, target string) (string, error) {
	local, err := a.files.Read(ctx, previous.Path)
	hash, stat, isListed := local.Hash, local.Stat, local.IsListed
	if errors.Is(err, host.ErrNotANote) {
		return target, nil
	}
	if err != nil || isListed || hash == "" {
		return target, err
	}
	isEquivalent := note.GetPathKey(previous.Path) == note.GetPathKey(target)
	isClaimed, err := a.hasPreviousPathClaim(ctx, previous, stat, target, isEquivalent)
	if isClaimed || err != nil {
		return target, err
	}

	if isEquivalent {
		localPath, err := a.moveAlias(ctx, previous.Path, target)
		if localPath != "" || err != nil {
			return localPath, err
		}
	}
	if hash != previous.BaseHash {
		return target, nil
	}
	return target, a.removeFileAtBaseline(ctx, previous.Path, stat)
}

func (a *Adopter) removeFileAtBaseline(ctx context.Context, path string, baseline domain.FileStat) error {
	err := a.files.Remove(ctx, path, &baseline)
	if errors.Is(err, host.ErrNotExist) || errors.Is(err, host.ErrNotANote) || errors.Is(err, host.ErrStale) {
		return nil
	}
	return err
}

func (a *Adopter) hasPreviousPathClaim(ctx context.Context, previous transfer.FileRecord, baseline domain.FileStat, target string, isEquivalent bool) (bool, error) {
	pathKey := note.GetPathKey(previous.Path)
	for _, record := range a.records.List() {
		if bytes.Equal(record.FileID, previous.FileID) || note.GetPathKey(record.Path) != pathKey {
			continue
		}
		if record.Path == previous.Path || isEquivalent && record.Path == target {
			return true, nil
		}
		isMatch, err := a.isPreviousFileMatch(ctx, record.Path, baseline)
		if isMatch || err != nil {
			return isMatch, err
		}
	}
	return false, nil
}

func (a *Adopter) isPreviousFileMatch(ctx context.Context, path string, baseline domain.FileStat) (bool, error) {
	local, err := a.files.Read(ctx, path)
	hash, stat, isListed := local.Hash, local.Stat, local.IsListed
	if errors.Is(err, host.ErrNotANote) {
		return false, nil
	}
	return err == nil && !isListed && hash == baseline.Hash && stat.IsUnchanged(baseline), err
}

func (a *Adopter) moveAlias(ctx context.Context, from, to string) (string, error) {
	baseline, err := a.files.Stat(ctx, to)
	if errors.Is(err, host.ErrNotExist) || errors.Is(err, host.ErrFileAbsent) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	err = a.files.Move(ctx, from, to, &baseline)
	switch {
	case errors.Is(err, host.ErrAlreadyExists), errors.Is(err, host.ErrNotExist):
		return "", nil
	case errors.Is(err, host.ErrStale):
		return from, nil
	case errors.Is(err, host.ErrNotANote):
		return to, nil
	case err != nil:
		return "", err
	}
	return path.Join(path.Dir(from), path.Base(to)), nil
}
