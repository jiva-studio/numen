package vectorrecipe

import (
	"context"
	"errors"
	"fmt"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/vector"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
)

// RecipeDeleter deletes everything the index keeps under a recipe. The current recipe is refused with
// searchsource.ErrCurrentRecipe, checked in the deletion itself so the indexer cannot make the recipe
// current between the check and the deletion.
type RecipeDeleter interface {
	DeleteRecipe(ctx context.Context, recipe string) error
}

// DeleteVectorRecipe deletes the vectors of a recipe search does not answer by, from the index and from the files
// of every vault.
type DeleteVectorRecipe struct {
	deleter RecipeDeleter
	stored  *DeleteVectorRecipeDeps
}

// DeleteVectorRecipeDeps are the files of vectors the deletion drops from. Report receives a vault that lost files.
type DeleteVectorRecipeDeps struct {
	Vaults vaultport.VaultList
	Lock   *FilesLock
	Files  Files
	Format FileFormat
	States FileStates
	Report VaultReport
}

// NewDeleteVectorRecipe returns the use case over the recipes of the index.
func NewDeleteVectorRecipe(deleter RecipeDeleter) *DeleteVectorRecipe {
	return &DeleteVectorRecipe{deleter: deleter}
}

// WithFiles returns the use case that deletes the files of vectors of the recipe too.
func (u *DeleteVectorRecipe) WithFiles(deps DeleteVectorRecipeDeps) *DeleteVectorRecipe {
	return &DeleteVectorRecipe{deleter: u.deleter, stored: &deps}
}

// Execute deletes the vectors of the recipe. The current recipe is refused with
// searchsource.ErrCurrentRecipe: search answers by its vectors. A recipe the index does not hold
// deletes nothing. No file is read while the deletion runs.
func (u *DeleteVectorRecipe) Execute(ctx context.Context, recipe string) error {
	if u.stored == nil {
		return u.deleter.DeleteRecipe(ctx, recipe)
	}
	u.stored.Lock.mu.Lock()
	defer u.stored.Lock.mu.Unlock()
	if err := u.deleter.DeleteRecipe(ctx, recipe); err != nil {
		return err
	}
	vaults, err := u.stored.Vaults.List()
	if err != nil {
		return fmt.Errorf("list the vaults: %w", err)
	}
	var failures []error
	for _, v := range vaults {
		failures = append(failures, u.removeFiles(ctx, v, recipe))
	}
	return errors.Join(failures...)
}

func (u *DeleteVectorRecipe) removeFiles(ctx context.Context, v domain.Vault, recipe string) error {
	found, err := listVectorFiles(ctx, u.stored.Files, v)
	if err != nil || len(found) == 0 {
		return err
	}
	isRemoved := false
	err = u.stored.Lock.claimAndRun(ctx, v, func() error {
		named, err := u.listFilesOf(ctx, v, recipe)
		if err != nil {
			return err
		}
		for _, name := range named {
			if err := u.stored.Files.Remove(ctx, v, name); err != nil && !errors.Is(err, edit.ErrNotExist) {
				return err
			}
			if err := u.stored.States.ForgetFile(ctx, v.ID, name); err != nil {
				return err
			}
			isRemoved = true
		}
		return nil
	})
	if isRemoved {
		u.stored.Report(v.ID)
	}
	if err != nil {
		return fmt.Errorf("delete the files of vectors of %s: %w", v.ID, err)
	}
	return nil
}

func (u *DeleteVectorRecipe) listFilesOf(ctx context.Context, v domain.Vault, recipe string) ([]string, error) {
	found, err := listVectorFiles(ctx, u.stored.Files, v)
	if err != nil {
		return nil, err
	}
	states, err := u.stored.States.ListFiles(ctx, v.ID)
	if err != nil {
		return nil, err
	}
	var named []string
	for _, one := range found {
		data, err := readFile(ctx, u.stored.Files, v, one.Path)
		var file vector.File
		if err == nil {
			file, err = u.stored.Format.DecodeFile(ctx, data)
		}
		// A damaged file is of the recipe it was read with before.
		if errors.Is(err, vector.ErrDamagedFile) {
			state, _ := findState(states, one.Path)
			file.Recipe.Key, err = state.Recipe, nil
		}
		if errors.Is(err, edit.ErrNotExist) || errors.Is(err, vector.ErrNewerFile) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if file.Recipe.Key == recipe {
			named = append(named, one.Path)
		}
	}
	return named, nil
}
