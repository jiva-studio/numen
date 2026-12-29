package vectorrecipe

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vector"
	"github.com/jiva-studio/numen/libs/core/kernel/port/machineport"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
	"github.com/jiva-studio/numen/libs/shared/note/ulid"
)

// CleanFiles replaces a file this device wrote for the recipe in use, more than half of which no text of the vault
// has any more, by a new one with the rest.
type CleanFiles struct {
	lock   *FilesLock
	files  Files
	format FileFormat
	states FileStates
	used   UsedVectors
	recipe CurrentRecipe
	clock  machineport.Clock
	ids    ulid.Generator
	report VaultReport
}

// CleanFilesDeps are the parts the cleaning reads and writes. Report receives a vault whose files changed.
type CleanFilesDeps struct {
	Lock    *FilesLock
	Files   Files
	Format  FileFormat
	States  FileStates
	Used    UsedVectors
	Recipe  CurrentRecipe
	Clock   machineport.Clock
	Entropy machineport.Entropy
	Report  VaultReport
}

// NewCleanFiles returns the cleaning over its parts.
func NewCleanFiles(deps CleanFilesDeps) *CleanFiles {
	return &CleanFiles{
		lock: deps.Lock, files: deps.Files, format: deps.Format, states: deps.States, used: deps.Used,
		recipe: deps.Recipe, clock: deps.Clock, ids: ulid.NewGenerator(deps.Entropy), report: deps.Report,
	}
}

// Execute cleans the files of the vault. It does nothing without a recipe in use and while another process changes
// the files.
func (u *CleanFiles) Execute(ctx context.Context, v domain.Vault) error {
	recipe, isUsed := u.recipe()
	if !isUsed {
		return nil
	}
	own, err := u.listOwnFiles(ctx, v, recipe)
	if err != nil || len(own) == 0 {
		return err
	}
	err = u.lock.RunLocked(ctx, v, func() error { return u.clean(ctx, v, recipe) })
	if errors.Is(err, edit.ErrNotExist) || errors.Is(err, vault.ErrClaimed) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("clean the files of vectors of %s: %w", v.ID, err)
	}
	return nil
}

func (u *CleanFiles) listOwnFiles(ctx context.Context, v domain.Vault, recipe vector.Recipe) ([]vector.FileState, error) {
	states, err := u.states.ListFiles(ctx, v.ID)
	if err != nil {
		return nil, err
	}
	var unused []vector.FileState
	for _, state := range states {
		if !state.IsOwn || state.Recipe != recipe.Key {
			continue
		}
		used, total, err := u.used.ListUsedHashes(ctx, v.ID, state.Name)
		if err != nil {
			return nil, err
		}
		if len(used)*2 < total {
			unused = append(unused, state)
		}
	}
	return unused, nil
}

func (u *CleanFiles) clean(ctx context.Context, v domain.Vault, recipe vector.Recipe) error {
	unused, err := u.listOwnFiles(ctx, v, recipe)
	if err != nil {
		return err
	}
	for _, state := range unused {
		if err := u.rewrite(ctx, v, state); err != nil {
			return err
		}
		u.report(v.ID)
	}
	return nil
}

func (u *CleanFiles) rewrite(ctx context.Context, v domain.Vault, old vector.FileState) error {
	data, err := readFile(ctx, u.files, v, old.Name)
	if errors.Is(err, edit.ErrNotExist) {
		return u.states.ForgetFile(ctx, v.ID, old.Name)
	}
	var file vector.File
	if err == nil {
		file, err = u.format.DecodeFile(ctx, data)
	}
	if err != nil {
		return err
	}
	used, _, err := u.used.ListUsedHashes(ctx, v.ID, old.Name)
	if err != nil {
		return err
	}
	isUsed := make(map[string]bool, len(used))
	for _, hash := range used {
		isUsed[string(hash)] = true
	}
	file.Vectors = slices.DeleteFunc(file.Vectors, func(one vector.SharedVector) bool { return !isUsed[string(one.Hash)] })
	if err := u.writeRest(ctx, v, old, file); err != nil {
		return err
	}
	if err := u.files.Remove(ctx, v, old.Name); err != nil && !errors.Is(err, edit.ErrNotExist) {
		return err
	}
	return u.states.ForgetFile(ctx, v.ID, old.Name)
}

func (u *CleanFiles) writeRest(ctx context.Context, v domain.Vault, old vector.FileState, rest vector.File) error {
	if len(rest.Vectors) == 0 {
		return nil
	}
	name, err := createName(u.ids, u.clock)
	if err != nil {
		return err
	}
	data, err := u.format.AppendToFile(ctx, nil, rest)
	if err != nil {
		return err
	}
	state := vector.FileState{Name: name, Recipe: old.Recipe, IsOwn: true, IsCurrent: old.IsCurrent}
	return saveOwnFile(ctx, ownFile{files: u.files, states: u.states, vault: v}, state, data, listHashes(rest.Vectors))
}
