package file

import (
	"context"
	"fmt"
	"time"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
)

// ProviderFileLists are the files the providers list of the vaults and the times those lists were complete.
type ProviderFileLists interface {
	ListAbsentFiles(ctx context.Context, v domain.Vault) ([]vault.AbsentFile, error)
	ListCompleteTimes(ctx context.Context, v domain.Vault) (map[string]time.Time, error)
	RemoveFileList(ctx context.Context, v domain.Vault, provider string) error
}

// RemoveFileListDeps are what RemoveFileList is made over. ReportFiles receives the paths that left the vault, and
// ReportComplete the vault, whose files the provider no longer lists.
type RemoveFileListDeps struct {
	Lists          ProviderFileLists
	Index          edit.IndexUpdater
	ReportFiles    func(id domain.VaultID, paths []string)
	ReportComplete func(ctx context.Context, v domain.Vault)
}

// RemoveFileList removes the files a provider lists of a vault and this device does not hold.
type RemoveFileList struct{ deps RemoveFileListDeps }

func NewRemoveFileList(deps RemoveFileListDeps) *RemoveFileList {
	return &RemoveFileList{deps: deps}
}

// IsListing also finds a provider that only evicted files: an eviction lists a file without recording a list.
func (u *RemoveFileList) IsListing(ctx context.Context, v domain.Vault, provider string) (bool, error) {
	times, err := u.deps.Lists.ListCompleteTimes(ctx, v)
	if err != nil {
		return false, err
	}
	if _, isListing := times[provider]; isListing {
		return true, nil
	}
	paths, err := u.listPaths(ctx, v, provider)
	return len(paths) > 0, err
}

// Remove deletes the list of the provider and returns the paths that were in it, for Report. The provider must have no
// record of these files: it would take a file that is in neither the vault nor the list for a deleted one.
func (u *RemoveFileList) Remove(ctx context.Context, v domain.Vault, provider string) ([]string, error) {
	paths, err := u.listPaths(ctx, v, provider)
	if err != nil {
		return nil, err
	}
	return paths, u.deps.Lists.RemoveFileList(ctx, v, provider)
}

// Report takes the paths that Remove returned out of the index and tells that the files of the vault changed.
func (u *RemoveFileList) Report(ctx context.Context, v domain.Vault, paths []string) error {
	var err error
	if len(paths) > 0 {
		err = u.deps.Index(ctx, v, paths)
		u.deps.ReportFiles(v.ID, paths)
	}
	u.deps.ReportComplete(ctx, v)
	if err != nil {
		return fmt.Errorf("take the files a plugin listed of %s out of the index: %w", v.ID, err)
	}
	return nil
}

func (u *RemoveFileList) listPaths(ctx context.Context, v domain.Vault, provider string) ([]string, error) {
	listed, err := u.deps.Lists.ListAbsentFiles(ctx, v)
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, one := range listed {
		if one.Provider == provider {
			paths = append(paths, one.Path)
		}
	}
	return paths, nil
}
