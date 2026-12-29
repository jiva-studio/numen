package datafiles

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sync"
	"unicode/utf8"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/text"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// mostBytes is how many bytes one read of bytes returns, and mostText one read of a range of text.
const (
	mostBytes = 4 << 20
	mostText  = 16000
)

// Read reads declared files.
type Read struct {
	paths Paths
	files vaultport.DataReader
	// known is the hash of each file a ranged read hashed, so that a big file read in many ranges is hashed once
	// while its size and its modification time stay.
	known sync.Map
}

type knownFile struct {
	vault domain.VaultID
	name  string
}

type knownHash struct {
	size  int64
	mtime int64
	hash  string
}

// NewRead returns the reads of the declared files of a vault.
func NewRead(paths Paths, files vaultport.DataReader) *Read {
	return &Read{paths: paths, files: files}
}

// Execute returns the stat of the file, with the hash of its content.
func (u *Read) Execute(ctx context.Context, v domain.Vault, path string) (domain.FileStat, error) {
	name, _, err := u.paths.find(path)
	if err != nil {
		return domain.FileStat{}, err
	}
	return stat(ctx, u.files, v, path, name)
}

// ExecuteContent returns the whole content of the file, with its stat.
func (u *Read) ExecuteContent(ctx context.Context, v domain.Vault, path string) ([]byte, domain.FileStat, error) {
	found, content, err := u.read(ctx, v, path, 0, math.MaxInt64)
	if err != nil {
		return nil, domain.FileStat{}, err
	}
	found.Hash = domain.HashContent(content)
	return content, found, nil
}

// ExecuteBytes returns at most length bytes of the file from start, and the stat of the whole file. A start below
// zero and a length outside 1 to mostBytes return plugin.ErrInvalidRange.
func (u *Read) ExecuteBytes(
	ctx context.Context, v domain.Vault, path string, start, length int64,
) ([]byte, domain.FileStat, error) {
	if start < 0 || length < 1 || length > mostBytes {
		return nil, domain.FileStat{}, fmt.Errorf("read %d bytes of %s from %d: %w", length, path, start, plugin.ErrInvalidRange)
	}
	found, content, err := u.read(ctx, v, path, start, length)
	if err != nil {
		return nil, domain.FileStat{}, err
	}
	return content, found, nil
}

// ExecuteFileRange returns at most length bytes of text of the file from start, cut to whole characters.
func (u *Read) ExecuteFileRange(
	ctx context.Context, v domain.Vault, path string, start, length int,
) (plugin.FileRange, error) {
	if length <= 0 || length > mostText {
		length = mostText
	}
	raw, found, err := u.ExecuteBytes(ctx, v, path, int64(start), int64(length))
	if err != nil {
		return plugin.FileRange{}, err
	}
	begin, raw := text.TrimToWholeCharacters(start, raw, int(found.Size))
	if !utf8.Valid(raw) {
		return plugin.FileRange{}, fmt.Errorf("read %s from %d: %w", path, begin, plugin.ErrNotText)
	}
	return plugin.FileRange{Text: string(raw), Start: begin, Stat: found}, nil
}

func (u *Read) read(
	ctx context.Context, v domain.Vault, path string, start, length int64,
) (_ domain.FileStat, _ []byte, err error) {
	name, _, err := u.paths.find(path)
	if err != nil {
		return domain.FileStat{}, nil, err
	}
	found, err := u.statKnown(ctx, v, path, name)
	if err != nil {
		return domain.FileStat{}, nil, err
	}
	file, err := u.files.Open(ctx, v, name)
	if err != nil {
		return domain.FileStat{}, nil, err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	content, err := readFrom(file, path, min(start, found.Size), length)
	if err != nil {
		return domain.FileStat{}, nil, err
	}
	return found, content, nil
}

func (u *Read) statKnown(ctx context.Context, v domain.Vault, path, name string) (domain.FileStat, error) {
	found, err := u.files.Stat(ctx, v, name)
	if err != nil {
		return domain.FileStat{}, err
	}
	key := knownFile{vault: v.ID, name: name}
	if value, ok := u.known.Load(key); ok {
		if last, isHash := value.(knownHash); isHash && last.size == found.Size && last.mtime == found.ModTime.UnixNano() {
			found.Path, found.Kind, found.Hash = path, domain.KindFile, last.hash
			return found, nil
		}
	}
	hashed, err := stat(ctx, u.files, v, path, name)
	if err != nil {
		return domain.FileStat{}, err
	}
	u.known.Store(key, knownHash{size: hashed.Size, mtime: hashed.ModTime.UnixNano(), hash: hashed.Hash})
	return hashed, nil
}

// IsInServiceFolder reports whether the path leads into the service folder, where only declared files are read.
func (u *Read) IsInServiceFolder(path string) bool { return u.paths.IsInServiceFolder(path) }
