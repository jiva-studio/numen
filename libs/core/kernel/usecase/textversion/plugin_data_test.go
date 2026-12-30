package textversion_test

import (
	"context"
	"errors"
	"fmt"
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

// pluginFileList is the files a plugin lists of the vault of the scene, and the process of the plugin.
type pluginFileList struct {
	t         *testing.T
	scene     *scene
	isListing bool
	stopErr   error
	steps     []string
}

func (l *pluginFileList) IsListing(context.Context, domain.Vault, string) (bool, error) {
	return l.isListing, nil
}

func (l *pluginFileList) StopPlugin(_ context.Context, pluginID string) error {
	l.record("stop", pluginID)
	return l.stopErr
}

func (l *pluginFileList) Execute(_ context.Context, _ domain.Vault, pluginID string) error {
	l.record("remove the list", pluginID)
	return nil
}

func (l *pluginFileList) record(step, pluginID string) {
	l.t.Helper()
	size, err := textversion.NewPluginData(l.scene.versions.Versions, l.scene.stores.Folders).GetPluginData(l.t.Context(), l.scene.vault, pluginID)
	if err != nil {
		l.t.Fatal(err)
	}
	l.steps = append(l.steps, fmt.Sprintf("%s with %d files", step, size.FileCount))
}

func TestDeletePluginDataRemovesTheFileListAfterTheRecords(t *testing.T) {
	const stopped, removed = "stop with 1 files", "remove the list with 0 files"
	for name, one := range map[string]struct {
		isListing bool
		stopErr   error
		operation string
		want      []string
		wantErr   error
	}{
		"a plugin that lists files":               {isListing: true, want: []string{stopped, removed}},
		"a plugin that lists none":                {},
		"a plugin that does not stop":             {isListing: true, stopErr: errBroken, want: []string{stopped}, wantErr: errBroken},
		"a plugin whose folder cannot be deleted": {isListing: true, operation: "delete", want: []string{stopped}, wantErr: errBroken},
	} {
		t.Run(name, func(t *testing.T) {
			s := newScene(t)
			s.writePluginFile(t, ocr)
			list := &pluginFileList{t: t, scene: s, isListing: one.isListing, stopErr: one.stopErr}
			folders := failingFolders{PluginStores: s.stores.Folders, operation: one.operation}
			data := textversion.NewPluginData(s.versions.Versions, folders).WithFileLists(list, list)

			if err := data.DeletePluginData(t.Context(), s.vault, ocr); !errors.Is(err, one.wantErr) {
				t.Fatalf("err = %v, want %v", err, one.wantErr)
			}

			if !slices.Equal(list.steps, one.want) {
				t.Errorf("the steps are %q, want %q", list.steps, one.want)
			}
			size, err := data.GetPluginData(t.Context(), s.vault, ocr)
			if isKept := size.FileCount == 1; err != nil || isKept != (one.wantErr != nil) {
				t.Errorf("the folder holds %+v (%v), want it kept only after a failure", size, err)
			}
		})
	}
}
