package file

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/port/machineport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
	"github.com/jiva-studio/numen/libs/shared/note/conflictcopy"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
)

// TextWriters creates and replaces files of a vault.
type TextWriters interface {
	FileWriters
	FileCreator
}

// SaveText writes the text of a person over a file of a vault and keeps the version another program wrote.
type SaveText struct {
	read      *ReadFile
	writers   TextWriters
	index     edit.IndexUpdater
	now       machineport.Clock
	admission vaultport.WriteAdmission
}

func NewSaveText(
	read *ReadFile, writers TextWriters, index edit.IndexUpdater, now machineport.Clock, admission vaultport.WriteAdmission,
) SaveText {
	return SaveText{read: read, writers: writers, index: index, now: now, admission: admission}
}

// Execute replaces the file with the text. A version that is not the baseline goes first into a conflict copy beside
// the file, unless it has the same text. With no baseline every version found is kept so, and a missing file is
// created. A file that is gone since the baseline is edit.ErrNotExist and is not created. When the copy cannot be
// created the file is left unchanged; no free name for it is domain.ErrNoFreeName and edit.ErrStale. A file that
// changes at every attempt is edit.ErrStale. The index is reported as WriteFile does.
func (u SaveText) Execute(
	ctx context.Context, v domain.Vault, path, text string, baseline domain.FileStat,
) (WriteResult, error) {
	if err := vault.CheckWrite(ctx, v); err != nil {
		return WriteResult{}, err
	}
	release, err := u.admission.Begin()
	if err != nil {
		return WriteResult{}, err
	}
	defer release()
	saving := textSave{SaveText: u, vault: v, path: path, text: text, baseline: baseline}
	stat, err := conflictcopy.Save(func() (domain.FileStat, error) { return saving.write(ctx) })
	if err != nil {
		return WriteResult{}, err
	}
	if err := edit.WrapIndexOutdated(u.index(ctx, v, slices.Concat([]string{path}, saving.copies)), path); err != nil {
		return WriteResult{FileStat: stat, IndexOutdated: true}, err
	}
	return WriteResult{FileStat: stat}, nil
}

type textSave struct {
	SaveText
	vault    domain.Vault
	path     string
	text     string
	baseline domain.FileStat
	copies   []string
}

func (s *textSave) write(ctx context.Context) (domain.FileStat, error) {
	found, err := s.read.Execute(ctx, s.vault, s.path)
	if errors.Is(err, edit.ErrNotExist) && s.baseline.IsZero() {
		found, err = s.create(ctx)
	}
	if err != nil {
		return domain.FileStat{}, err
	}
	if string(found.Content) == s.text {
		return found.Stat, nil
	}
	if found.Stat.Hash != s.baseline.Hash && !edit.IsSameProse(string(found.Content), s.text) {
		if err := s.keep(ctx, found.Content); err != nil {
			return domain.FileStat{}, err
		}
	}
	writer, err := s.writers.OpenFileWriter(s.vault)
	if err != nil {
		return domain.FileStat{}, err
	}
	written, err := writer.WriteFile(ctx, s.path, []byte(s.text), found.Stat)
	if err != nil {
		return domain.FileStat{}, err
	}
	stat := written.Stat
	stat.Version = written.Version
	return stat, nil
}

func (s *textSave) create(ctx context.Context) (FileContent, error) {
	if err := s.createNew(ctx, s.path, []byte(s.text)); err != nil {
		return FileContent{}, err
	}
	return s.read.Execute(ctx, s.vault, s.path)
}

func (s *textSave) createNew(ctx context.Context, path string, content []byte) error {
	err := s.writers.CreateFile(ctx, s.vault, path, content)
	if errors.Is(err, vault.ErrAlreadyExists) {
		return fmt.Errorf("create %s: %w", path, edit.ErrStale)
	}
	return err
}

func (s *textSave) keep(ctx context.Context, content []byte) error {
	files := conflictcopy.Files{
		Create: s.createNew,
		Read: func(ctx context.Context, path string) ([]byte, error) {
			held, err := s.read.Execute(ctx, s.vault, path)
			return held.Content, err
		},
	}
	copyPath, err := conflictcopy.Keep(ctx, files, s.path, s.now.Now(), content)
	if err == nil {
		s.copies = append(s.copies, copyPath)
	}
	return err
}
