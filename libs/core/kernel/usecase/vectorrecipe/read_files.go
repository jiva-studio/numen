package vectorrecipe

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vector"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
)

// ReadFiles brings into the index the vectors of the files of a vault that are new or changed.
type ReadFiles struct {
	lock    *FilesLock
	files   Files
	format  FileFormat
	states  FileStates
	vectors VectorImporter
	recipe  CurrentRecipe
	report  VaultReport
}

// ReadFilesDeps are the parts the read reads and writes. Report receives a vault that brought vectors the index
// did not hold.
type ReadFilesDeps struct {
	Lock    *FilesLock
	Files   Files
	Format  FileFormat
	States  FileStates
	Vectors VectorImporter
	Recipe  CurrentRecipe
	Report  VaultReport
}

// NewReadFiles returns the read over its parts.
func NewReadFiles(deps ReadFilesDeps) *ReadFiles {
	return &ReadFiles{
		lock: deps.Lock, files: deps.Files, format: deps.Format, states: deps.States, vectors: deps.Vectors,
		recipe: deps.Recipe, report: deps.Report,
	}
}

// Execute reads the files that are new or changed since they were read. A damaged file is skipped and returned in
// skipped once; a file of a newer version is left. It reads nothing while another process changes the files.
func (u *ReadFiles) Execute(ctx context.Context, v domain.Vault) (skipped []error, err error) {
	found, err := listVectorFiles(ctx, u.files, v)
	if err != nil {
		return nil, err
	}
	states, err := u.states.ListFiles(ctx, v.ID)
	if err != nil || len(found) == 0 && len(states) == 0 {
		return nil, err
	}
	err = u.lock.RunLocked(ctx, v, func() (err error) {
		skipped, err = u.read(ctx, v)
		return err
	})
	if errors.Is(err, edit.ErrNotExist) || errors.Is(err, vault.ErrClaimed) {
		return skipped, nil
	}
	if err != nil {
		return skipped, fmt.Errorf("read the files of vectors of %s: %w", v.ID, err)
	}
	return skipped, nil
}

func (u *ReadFiles) read(ctx context.Context, v domain.Vault) (skipped []error, err error) {
	found, err := listVectorFiles(ctx, u.files, v)
	if err != nil {
		return nil, err
	}
	states, err := u.states.ListFiles(ctx, v.ID)
	if err != nil {
		return nil, err
	}
	if err := u.forgetMissing(ctx, v, states, found); err != nil {
		return nil, err
	}
	added := 0
	defer func() {
		if added > 0 {
			u.report(v.ID)
		}
	}()
	for _, one := range found {
		state, isKnown := findState(states, one.Path)
		if isKnown && state.Size == one.Size && state.ModTime.Equal(one.ModTime) {
			continue
		}
		state.Name, state.Size, state.ModTime = one.Path, one.Size, one.ModTime
		count, err := u.readOne(ctx, v, state)
		if errors.Is(err, vector.ErrDamagedFile) {
			skipped = append(skipped, fmt.Errorf("skip the file of vectors %s of %s: %w", state.Name, v.ID, err))
			err = u.states.SaveFile(ctx, v.ID, state, nil)
		}
		added += count
		if err != nil {
			return skipped, err
		}
	}
	return skipped, nil
}

func (u *ReadFiles) forgetMissing(
	ctx context.Context, v domain.Vault, states []vector.FileState, found []domain.FileStat,
) error {
	for _, state := range states {
		if !slices.ContainsFunc(found, func(one domain.FileStat) bool { return one.Path == state.Name }) {
			if err := u.states.ForgetFile(ctx, v.ID, state.Name); err != nil {
				return err
			}
		}
	}
	return nil
}

func (u *ReadFiles) readOne(ctx context.Context, v domain.Vault, state vector.FileState) (int, error) {
	file, added, err := u.importFile(ctx, v, state.Name)
	switch {
	case errors.Is(err, edit.ErrNotExist), errors.Is(err, vector.ErrNewerFile):
		return 0, nil
	case err != nil:
		return 0, err
	}
	state.Recipe = file.Recipe.Key
	return added, u.states.SaveFile(ctx, v.ID, state, listHashes(file.Vectors))
}

func (u *ReadFiles) importFile(ctx context.Context, v domain.Vault, name string) (vector.File, int, error) {
	data, err := readFile(ctx, u.files, v, name)
	if err != nil {
		return vector.File{}, 0, err
	}
	file, err := u.format.DecodeFile(ctx, data)
	if err != nil {
		return vector.File{}, 0, err
	}
	if current, isUsed := u.recipe(); isUsed && current.Key == file.Recipe.Key && current.Width != file.Recipe.Width {
		return vector.File{}, 0, fmt.Errorf("%w: a width of %d for a recipe of %d", vector.ErrDamagedFile, file.Recipe.Width, current.Width)
	}
	added, err := u.vectors.ImportVectors(ctx, file.Recipe, file.Vectors)
	return file, added, err
}
