package vectorrecipe

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/vector"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
)

// largestFile is the most bytes read of one file of vectors.
const largestFile = 4 * vector.FileSizeLimit

// FilesLock lets one caller at a time, among the callers of this process and the other processes, change the files
// of vectors.
type FilesLock struct {
	mu     sync.Mutex
	claims Claims
}

// NewFilesLock returns the lock over the claims on the vaults.
func NewFilesLock(claims Claims) *FilesLock { return &FilesLock{claims: claims} }

// RunLocked calls run while no other caller changes the files of the vault. It returns vault.ErrClaimed while
// another process does.
func (l *FilesLock) RunLocked(ctx context.Context, v domain.Vault, run func() error) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.claimAndRun(ctx, v, run)
}

func (l *FilesLock) claimAndRun(ctx context.Context, v domain.Vault, run func() error) (err error) {
	release, err := l.claims.Claim(ctx, v, vector.FilesFolder)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, release()) }()
	return run()
}

func listVectorFiles(ctx context.Context, files Files, v domain.Vault) ([]domain.FileStat, error) {
	found, err := files.List(ctx, v, vector.FilesFolder)
	if errors.Is(err, edit.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("list the files of vectors of %s: %w", v.ID, err)
	}
	var named []domain.FileStat
	for _, one := range found {
		if vector.IsFileName(one.Path) {
			named = append(named, one)
		}
	}
	return named, nil
}

func readFile(ctx context.Context, files Files, v domain.Vault, name string) (data []byte, err error) {
	file, err := files.Open(ctx, v, name)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	data, err = io.ReadAll(io.LimitReader(file, largestFile+1))
	if err == nil && len(data) > largestFile {
		err = fmt.Errorf("%s is larger than a file of vectors is: %w", name, vector.ErrDamagedFile)
	}
	return data, err
}

func findState(states []vector.FileState, name string) (vector.FileState, bool) {
	for _, one := range states {
		if one.Name == name {
			return one, true
		}
	}
	return vector.FileState{}, false
}

func listHashes(vectors []vector.SharedVector) [][]byte {
	hashes := make([][]byte, 0, len(vectors))
	for _, one := range vectors {
		hashes = append(hashes, one.Hash)
	}
	return hashes
}
