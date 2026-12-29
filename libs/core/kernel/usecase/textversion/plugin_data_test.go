package textversion_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/textversion"
)

func (s *scene) writePluginFile(t *testing.T, pluginID string) {
	t.Helper()
	folder, err := s.stores.Folders.OpenWriter(s.vault, pluginID)
	if err != nil {
		t.Fatal(err)
	}
	if err := folder.Write(t.Context(), "progress.json", []byte("{}")); err != nil {
		t.Fatal(err)
	}
}

func TestDeletePluginDataRemovesTheFolderAndTheRecords(t *testing.T) {
	s := newScene(t)
	s.recordScan(t)
	s.writePluginFile(t, pdfReader)
	s.writePluginFile(t, ocr)
	s.requestText(t)
	s.runEntry(t, ocr)
	s.listener.take()
	data := textversion.NewPluginData(s.versions.Versions, s.stores.Folders)
	size, err := data.GetPluginData(t.Context(), s.vault, ocr)
	if err != nil || size.FileCount != 1 || size.ByteCount == 0 {
		t.Fatalf("the recognizer's folder holds %+v (%v), want one file", size, err)
	}

	if err := data.DeletePluginData(t.Context(), s.vault, ocr); err != nil {
		t.Fatal(err)
	}

	if size, err := data.GetPluginData(t.Context(), s.vault, ocr); err != nil || size.FileCount != 0 {
		t.Fatalf("after the delete the recognizer's folder holds %+v (%v)", size, err)
	}
	listing, err := s.versions.Texts.ListVersions(t.Context(), s.vault, scanPath, s.getContentHash())
	if err != nil {
		t.Fatal(err)
	}
	if len(listing.Versions) != 1 || listing.Versions[0].PluginID != pdfReader || listing.Live != s.getReaderVersion() {
		t.Fatalf("after the delete the scan has %+v, want the reader's version alone and live", listing)
	}
	if size, err := data.GetPluginData(t.Context(), s.vault, pdfReader); err != nil || size.FileCount != 1 {
		t.Fatalf("the reader's folder holds %+v (%v), want its file kept", size, err)
	}
	if got := s.listener.take(); !slices.Equal(got, []string{scanPath}) {
		t.Fatalf("deleting the data reported %v, want one change of %s", got, scanPath)
	}
}

type protectedStore struct{}

func (protectedStore) IsOwner(id string) bool { return id == ocr }

func (protectedStore) Delete(context.Context, domain.VaultID, string, func() error) error {
	return errors.New("unexpected deletion")
}

func TestOwnerRequiresCoordinatedDeletion(t *testing.T) {
	s := newScene(t)
	s.writePluginFile(t, ocr)
	s.runEntry(t, ocr)
	data := textversion.NewPluginData(s.versions.Versions, s.stores.Folders)

	protected := data.WithCleanup(protectedStore{})
	if err := protected.DeletePluginData(t.Context(), s.vault, ocr); !errors.Is(err, plugin.ErrStoreCleanup) {
		t.Fatalf("delete: %v", err)
	}
	size, err := data.GetPluginData(t.Context(), s.vault, ocr)
	if err != nil || size.FileCount != 1 {
		t.Fatalf("protected folder: %+v, %v", size, err)
	}
	listing, err := s.versions.Texts.ListVersions(t.Context(), s.vault, scanPath, s.getContentHash())
	if err != nil || len(listing.Versions) != 1 {
		t.Fatalf("protected versions: %+v, %v", listing, err)
	}
	if err := data.DeletePluginData(t.Context(), s.vault, ocr); err != nil {
		t.Fatalf("original data: %v", err)
	}
}
