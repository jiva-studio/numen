package history

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"

	historydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/history"
)

// largestFile is the most bytes read of one file of the history: the entry that passes the limit of a file holds
// two contents.
const largestFile = 2*historydomain.MaxSharedContentSize + historydomain.FileSizeLimit

// VaultReport receives a vault whose files of the history or whose entries changed.
type VaultReport func(vaultID domain.VaultID)

// FilesLock lets one caller at a time, among the callers of this process and the other processes, change the files
// of the history.
type FilesLock struct {
	mu     sync.Mutex
	claims Claims
}

// NewFilesLock returns the lock over the claims on the vaults.
func NewFilesLock(claims Claims) *FilesLock { return &FilesLock{claims: claims} }

// RunLocked calls run while no other caller changes the files of the vault. It returns vault.ErrClaimed while
// another process does.
func (l *FilesLock) RunLocked(ctx context.Context, v domain.Vault, run func() error) (err error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	release, err := l.claims.Claim(ctx, v, historydomain.FilesFolder)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, release()) }()
	return run()
}

// listHistoryFiles returns the files of the history the vault holds, and none for a vault that is not there.
func listHistoryFiles(ctx context.Context, files Files, v domain.Vault) ([]domain.FileStat, error) {
	found, err := files.List(ctx, v, historydomain.FilesFolder)
	if errors.Is(err, edit.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("list the history files of %s: %w", v.ID, err)
	}
	var named []domain.FileStat
	for _, one := range found {
		if historydomain.IsFileName(one.Path) {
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
		err = fmt.Errorf("%s is larger than a file of the history is: %w", name, historydomain.ErrDamagedFile)
	}
	return data, err
}

func findState(states []historydomain.FileState, name string) (historydomain.FileState, bool) {
	for _, one := range states {
		if one.Name == name {
			return one, true
		}
	}
	return historydomain.FileState{}, false
}
