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
	if err != nil || size.FileCount != 1 || size.ByteCount != 2 {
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

type sourceRemoval struct {
	owner string
	err   error
}

func (s *sourceRemoval) RemoveOwner(_ context.Context, _ domain.Vault, owner string) error {
	s.owner = owner
	return s.err
}

func TestPluginDeletionStopsOnSourceRemovalFailure(t *testing.T) {
	s := newScene(t)
	s.runEntry(t, ocr)
	removal := &sourceRemoval{err: errBroken}
	data := textversion.NewPluginData(s.versions.Versions, s.stores.Folders).WithSourceRemoval(func() textversion.SourceRemoval {
		return removal
	})
	if err := data.DeletePluginData(t.Context(), s.vault, ocr); !errors.Is(err, errBroken) || removal.owner != ocr {
		t.Fatalf("source removal for %q returned %v", removal.owner, err)
	}
	if records := s.stores.ListRecords(t, ""); len(records) != 1 {
		t.Errorf("records after the failure = %v", records)
	}
	removal.err = nil
	if err := data.DeletePluginData(t.Context(), s.vault, ocr); err != nil {
		t.Fatal(err)
	}
	if records := s.stores.ListRecords(t, ""); len(records) != 0 {
		t.Errorf("records after retry = %v", records)
	}
}

type protectedStore struct{}

func (protectedStore) IsOwner(id string) bool { return id == ocr }

func (protectedStore) Delete(context.Context, domain.VaultID, string, func() error) error {
	return errors.New("unexpected deletion")
}

func TestConfirmedDeletionKeepsVersionsWhenTheOwnerFails(t *testing.T) {
	s := newScene(t)
	s.writePluginFile(t, ocr)
	s.runEntry(t, ocr)
	data := textversion.NewPluginData(s.versions.Versions, s.stores.Folders).WithCleanup(protectedStore{})
	if err := data.DeleteConfirmed(t.Context(), s.vault, ocr, true); err == nil {
		t.Fatal("the owner failed, want a deletion error")
	}
	if records := s.stores.ListRecords(t, ""); len(records) != 1 {
		t.Errorf("records = %v, want the owner's original version", records)
	}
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
	listErr   error
	stopErr   error
	steps     []string
}

func (l *pluginFileList) IsListing(context.Context, domain.Vault, string) (bool, error) {
	return l.isListing, l.listErr
}

func (l *pluginFileList) RunStopped(ctx context.Context, pluginID string, run func() error) error {
	l.record(ctx, "stop", pluginID)
	if l.stopErr != nil {
		return l.stopErr
	}
	err := run()
	l.record(ctx, "start", pluginID)
	return err
}

func (l *pluginFileList) Remove(ctx context.Context, _ domain.Vault, pluginID string) ([]string, error) {
	l.record(ctx, "remove the list", pluginID)
	return []string{scanPath}, nil
}

func (l *pluginFileList) Report(_ context.Context, _ domain.Vault, paths []string) error {
	l.steps = append(l.steps, fmt.Sprintf("report %q", paths))
	return nil
}

func (l *pluginFileList) record(ctx context.Context, step, pluginID string) {
	l.t.Helper()
	size, err := textversion.NewPluginData(l.scene.versions.Versions, l.scene.stores.Folders).GetPluginData(ctx, l.scene.vault, pluginID)
	if err != nil {
		l.t.Fatal(err)
	}
	l.steps = append(l.steps, fmt.Sprintf("%s with %d files", step, size.FileCount))
}

func TestDeletePluginDataRemovesTheFileListAfterTheRecords(t *testing.T) {
	const stopped = "stop with 1 files"
	removed := []string{stopped, "remove the list with 0 files", "start with 0 files", fmt.Sprintf("report %q", []string{scanPath})}
	for name, one := range map[string]struct {
		isListing bool
		listErr   error
		stopErr   error
		operation string
		want      []string
		wantErr   error
	}{
		"a plugin that lists files":               {isListing: true, want: removed},
		"a plugin that lists none":                {},
		"a failed list lookup":                    {listErr: errBroken, wantErr: errBroken},
		"a plugin that does not stop":             {isListing: true, stopErr: errBroken, want: []string{stopped}, wantErr: errBroken},
		"a plugin whose folder cannot be deleted": {isListing: true, operation: "delete", want: []string{stopped, "start with 1 files"}, wantErr: errBroken},
	} {
		t.Run(name, func(t *testing.T) {
			s := newScene(t)
			s.writePluginFile(t, ocr)
			list := &pluginFileList{t: t, scene: s, isListing: one.isListing, listErr: one.listErr, stopErr: one.stopErr}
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
