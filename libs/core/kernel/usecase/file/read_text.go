package file

import (
	"context"
	"fmt"
	"unicode/utf8"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
)

// ReadText reads a whole file of a vault as UTF-8 text, with the stat ReadFile answers. A file over
// vault.DefaultMaxNoteBytes is edit.ErrTooLarge and is not read; bytes that are not UTF-8 are vault.ErrNotText.
type ReadText struct {
	read *ReadFile
}

func NewReadText(readers vaultport.VaultReaders, versions VaultVersions) *ReadText {
	return &ReadText{read: NewReadFile(readers, versions)}
}

func (u *ReadText) Execute(ctx context.Context, v domain.Vault, path string) (FileContent, error) {
	read, err := u.read.readWithin(ctx, v, path, vault.DefaultMaxNoteBytes)
	if err != nil {
		return FileContent{}, err
	}
	if !utf8.Valid(read.Content) {
		return FileContent{}, fmt.Errorf("%s: %w", path, vault.ErrNotText)
	}
	return read, nil
}
