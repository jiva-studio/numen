package vectorrecipe

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vector"
	"github.com/jiva-studio/numen/libs/core/kernel/port/machineport"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
	"github.com/jiva-studio/numen/libs/shared/note/ulid"
)

// entryOverhead is about what one vector takes in a file, without its bytes and its hash.
const entryOverhead = 48

// WriteFiles copies the vectors of the recipe in use that are in no file of a vault into the files of this device,
// adding to its file and starting a new one past the size of a file.
type WriteFiles struct {
	lock    *FilesLock
	files   Files
	format  FileFormat
	states  FileStates
	vectors UnwrittenVectors
	recipe  CurrentRecipe
	clock   machineport.Clock
	ids     ulid.Generator
	report  VaultReport
}

// WriteFilesDeps are the parts the write reads and writes. Report receives a vault that got a file written.
type WriteFilesDeps struct {
	Lock    *FilesLock
	Files   Files
	Format  FileFormat
	States  FileStates
	Vectors UnwrittenVectors
	Recipe  CurrentRecipe
	Clock   machineport.Clock
	Entropy machineport.Entropy
	Report  VaultReport
}

// NewWriteFiles returns the write over its parts.
func NewWriteFiles(deps WriteFilesDeps) *WriteFiles {
	return &WriteFiles{
		lock: deps.Lock, files: deps.Files, format: deps.Format, states: deps.States, vectors: deps.Vectors,
		recipe: deps.Recipe, clock: deps.Clock, ids: ulid.NewGenerator(deps.Entropy), report: deps.Report,
	}
}

// Execute writes the vectors of the texts of the vault that are in no file. It writes nothing without a recipe in
// use and while another process writes.
func (u *WriteFiles) Execute(ctx context.Context, v domain.Vault) error {
	recipe, isUsed := u.recipe()
	if !isUsed {
		return nil
	}
	pending, err := u.vectors.ListUnwritten(ctx, v.ID, recipe, 1)
	if err != nil || len(pending) == 0 {
		return err
	}
	err = u.lock.RunLocked(ctx, v, func() error { return u.write(ctx, v, recipe) })
	if errors.Is(err, edit.ErrNotExist) || errors.Is(err, vault.ErrClaimed) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("write the vectors of %s: %w", v.ID, err)
	}
	return nil
}

// openFile is a file the device adds to. A new file has no name and no bytes.
type openFile struct {
	name   string
	data   []byte
	hashes [][]byte
}

func (u *WriteFiles) write(ctx context.Context, v domain.Vault, recipe vector.Recipe) error {
	current, err := u.openCurrent(ctx, v, recipe)
	if err != nil {
		return err
	}
	for {
		room := (vector.FileSizeLimit-len(current.data))/(recipe.Width+vector.HashSize+entryOverhead) + 1
		pending, err := u.vectors.ListUnwritten(ctx, v.ID, recipe, max(room, 1))
		if err != nil || len(pending) == 0 {
			return err
		}
		if current, err = u.appendVectors(ctx, v, recipe, current, pending); err != nil {
			return err
		}
		u.report(v.ID)
	}
}

func (u *WriteFiles) openCurrent(ctx context.Context, v domain.Vault, recipe vector.Recipe) (openFile, error) {
	states, err := u.states.ListFiles(ctx, v.ID)
	if err != nil {
		return openFile{}, err
	}
	for _, state := range states {
		if !state.IsOwn || !state.IsCurrent || state.Recipe != recipe.Key {
			continue
		}
		data, err := readFile(ctx, u.files, v, state.Name)
		var file vector.File
		if err == nil {
			file, err = u.format.DecodeFile(ctx, data)
		}
		if errors.Is(err, edit.ErrNotExist) || errors.Is(err, vector.ErrDamagedFile) || errors.Is(err, vector.ErrNewerFile) {
			continue
		}
		if err != nil {
			return openFile{}, err
		}
		return openFile{name: state.Name, data: data, hashes: listHashes(file.Vectors)}, nil
	}
	return openFile{}, nil
}

func (u *WriteFiles) appendVectors(
	ctx context.Context, v domain.Vault, recipe vector.Recipe, current openFile, vectors []vector.SharedVector,
) (openFile, error) {
	if current.name == "" {
		name, err := createName(u.ids, u.clock)
		if err != nil {
			return openFile{}, err
		}
		current.name = name
	}
	data, err := u.format.AppendToFile(ctx, current.data, vector.File{Recipe: recipe, Vectors: vectors})
	if err != nil {
		return openFile{}, err
	}
	current.data, current.hashes = data, append(current.hashes, listHashes(vectors)...)
	state := vector.FileState{Name: current.name, Recipe: recipe.Key, IsOwn: true, IsCurrent: len(data) <= vector.FileSizeLimit}
	if err := saveOwnFile(ctx, ownFile{files: u.files, states: u.states, vault: v}, state, data, current.hashes); err != nil {
		return openFile{}, err
	}
	if !state.IsCurrent {
		return openFile{}, nil
	}
	return current, nil
}

// ownFile is where a file this device writes goes.
type ownFile struct {
	files  Files
	states FileStates
	vault  domain.Vault
}

func saveOwnFile(ctx context.Context, to ownFile, state vector.FileState, data []byte, hashes [][]byte) error {
	if err := to.files.Write(ctx, to.vault, state.Name, bytes.NewReader(data)); err != nil {
		return err
	}
	found, err := listVectorFiles(ctx, to.files, to.vault)
	if err != nil {
		return err
	}
	for _, one := range found {
		if one.Path == state.Name {
			state.Size, state.ModTime = one.Size, one.ModTime
		}
	}
	return to.states.SaveFile(ctx, to.vault.ID, state, hashes)
}

func createName(ids ulid.Generator, clock machineport.Clock) (string, error) {
	id, err := ids.NewID(clock.Now())
	if err != nil {
		return "", err
	}
	return vector.FilesFolder + "/" + strings.ToLower(id) + ".db", nil
}
