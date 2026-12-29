package textversion

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/text"
)

// origin is what a new version is made from: its root, the file it is filed at, which is empty while no file of the
// vault has the root, and the records of the versions of that file or root.
type origin struct {
	path    string
	root    text.Root
	records []text.Record
}

// originFinder finds what a new version is made from among the files and the texts of a vault.
type originFinder struct{ texts *Texts }

func (u originFinder) findOrigin(ctx context.Context, v domain.Vault, version domain.TextVersion, inputSize int64) (origin, error) {
	contentHash, err := u.texts.records.findVersionedHash(ctx, v, version.Path)
	if err != nil && !errors.Is(err, text.ErrFileUnreadable) {
		return origin{}, err
	}
	records, err := u.texts.records.listRecords(ctx, v, version.Path, contentHash)
	if err != nil {
		return origin{}, err
	}
	at := origin{path: version.Path, records: records}
	switch {
	case version.IsFromProperty():
		if version.Source != "" || version.InputHash != "" {
			return origin{}, fmt.Errorf("%w: a version made from the property %s of %s has another source",
				text.ErrInvalidVersion, version.SourceProperty.Key, version.Path)
		}
		at.root = text.Root{Property: version.SourceProperty}
		return at, nil
	case version.Source != "":
		return u.findSourceOrigin(ctx, v, version, at)
	}
	return u.findContentOrigin(ctx, v, version, inputSize, at)
}

func (u originFinder) findSourceOrigin(ctx context.Context, v domain.Vault, version domain.TextVersion, at origin) (origin, error) {
	refusal := fmt.Errorf("%w: %s is no other version of %s", text.ErrInvalidVersion, version.Source, version.Path)
	if version.Source == version.GetID() {
		return origin{}, refusal
	}
	chosen := text.ChooseRecords(at.records)
	if i := indexOf(chosen, version.Source); i >= 0 {
		at.root = chosen[i].Root
		return at, nil
	}
	if version.InputHash == "" {
		return origin{}, refusal
	}
	records, err := u.listVaultRecords(ctx, v)
	if err != nil {
		return origin{}, err
	}
	i := slices.IndexFunc(records, func(one text.Record) bool {
		return one.Version.GetID() == version.Source && one.Version.TextHash == version.InputHash
	})
	if i < 0 {
		return origin{}, refusal
	}
	return u.findRootOrigin(ctx, v, records[i].Root)
}

func (u originFinder) findContentOrigin(
	ctx context.Context, v domain.Vault, version domain.TextVersion, inputSize int64, at origin,
) (origin, error) {
	root, err := u.readContentRoot(ctx, v, version.Path)
	if err != nil && !errors.Is(err, text.ErrFileUnreadable) {
		return origin{}, err
	}
	if err == nil && root.Hash == version.InputHash {
		// A file the vault does not list, as one in its trash, has a hash and no size.
		if root.Size == 0 {
			root.Size = inputSize
		}
		at.root = root
		return at, nil
	}
	if inputSize <= 0 || !isContentHash(version.InputHash) {
		return origin{}, errors.Join(err, fmt.Errorf("%w: %s was made from other content than %s has, of the size %d and the hash %q",
			text.ErrInvalidVersion, version.GetID(), version.Path, inputSize, version.InputHash))
	}
	return u.findRootOrigin(ctx, v, text.Root{Size: inputSize, Hash: version.InputHash})
}

func (u originFinder) readContentRoot(ctx context.Context, v domain.Vault, path string) (text.Root, error) {
	vault, err := u.texts.records.readers.Open(v)
	if err != nil {
		return text.Root{}, err
	}
	stat, err := vault.StatFile(ctx, path)
	if err != nil && !errors.Is(err, edit.ErrNotANote) {
		return text.Root{}, markFileFailure(ctx, err)
	}
	hash, err := u.texts.GetContentHash(ctx, v, path)
	return text.Root{Size: stat.Size, Hash: hash}, err
}

func (u originFinder) findRootOrigin(ctx context.Context, v domain.Vault, root text.Root) (origin, error) {
	path, err := u.texts.records.findRootPath(ctx, v, root)
	if err != nil {
		return origin{}, err
	}
	records, err := u.listVaultRecords(ctx, v)
	if err != nil {
		return origin{}, err
	}
	records = slices.DeleteFunc(records, func(one text.Record) bool { return one.Root != root })
	return origin{path: path, root: root, records: records}, nil
}

func (u originFinder) listVaultRecords(ctx context.Context, v domain.Vault) ([]text.Record, error) {
	reader, err := u.texts.records.stores.OpenVersionReader(v)
	if err != nil {
		return nil, err
	}
	return reader.ListVersionsUnder(ctx, "")
}

func isContentHash(hash string) bool {
	raw, err := hex.DecodeString(hash)
	return err == nil && len(raw) == sha256.Size
}
