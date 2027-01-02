package file_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwriter"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/file"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

type attachmentProvider struct {
	data  []byte
	count int
}

func (p *attachmentProvider) FetchFile(_ context.Context, v domain.Vault, path string) error {
	p.count++
	return os.WriteFile(filepath.Join(v.Path, filepath.FromSlash(path)), p.data, 0o600)
}

func (*attachmentProvider) DropDownload(context.Context, domain.Vault, string) error {
	return nil
}

func (*attachmentProvider) GetDownloadProgress(context.Context, domain.Vault, string) (vault.DownloadProgress, error) {
	return vault.DownloadProgress{}, nil
}

func TestAListedAttachmentIsFetchedOnlyWhenAbsent(t *testing.T) {
	phone := newPhone(t, nil)
	entry := getGuideEntry("image")
	entry.Path = "sea.png"
	phone.putEntry(t, entry)
	provider := &attachmentProvider{data: []byte("image")}
	read := file.NewReadAttachment(file.NewReadFile(phone.readers, vaultwriter.VaultWriters{}), file.NewFetchFile(provider))

	for range 2 {
		got, err := read.Execute(t.Context(), phone.vault, entry.Path)
		if err != nil || string(got) != "image" {
			t.Fatalf("read %q with %v", got, err)
		}
	}
	if provider.count != 1 {
		t.Errorf("the provider fetched the file %d times", provider.count)
	}
}

func TestAnAbsentFileStillOwnsItsPath(t *testing.T) {
	phone := newPhone(t, nil)
	entry := getGuideEntry("image")
	entry.Path = "sea.png"
	phone.putEntry(t, entry)
	writers := vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}
	create := file.NewCreateFile(writers, func(context.Context, domain.Vault, []string) error { return nil })
	attachments := file.NewCreateAttachment(create, phone.absent, nil)
	err := attachments.Execute(t.Context(), phone.vault, entry.Path, []byte("new image"))
	if !errors.Is(err, vault.ErrAlreadyExists) {
		t.Fatalf("a listed file answered %v", err)
	}
	if _, err := os.Stat(filepath.Join(phone.vault.Path, entry.Path)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a listed file was replaced: %v", err)
	}
}
