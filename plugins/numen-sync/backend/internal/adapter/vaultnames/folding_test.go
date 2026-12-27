package vaultnames_test

import (
	"context"
	"maps"
	"testing"

	"golang.org/x/text/unicode/norm"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/vaultnames"
)

// foldingDisk is a disk that finds a file by a name of either form, as the disk of a Mac does, and keeps the name the
// file was made with.
type foldingDisk struct{ *diskStub }

func (f foldingDisk) find(path string) string {
	for name := range f.files {
		if norm.NFC.String(name) == norm.NFC.String(path) {
			return name
		}
	}
	return path
}

func (f foldingDisk) StatFile(ctx context.Context, path string) (domain.FileStat, error) {
	return f.diskStub.StatFile(ctx, f.find(path))
}

func (f foldingDisk) Read(ctx context.Context, path string) ([]byte, domain.FileStat, error) {
	return f.diskStub.Read(ctx, f.find(path))
}

func (f foldingDisk) Write(ctx context.Context, path string, content []byte, baseline domain.FileStat) (domain.FileStat, error) {
	return f.diskStub.Write(ctx, f.find(path), content, baseline)
}

func TestFiles_OnADiskThatFoldsNamesListsOneNoteAndWritesOneFile(t *testing.T) {
	disk := foldingDisk{newDiskStub(map[string]string{decomposed: "one"})}
	files := vaultnames.New().GetFiles(vaultID, createPagedFeed(t, disk, createPage(createChange(host.EventFileAdded, 1, 1, decomposed))))

	paths := listPaths(t, files)
	_, stat, err := files.Read(t.Context(), composed)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := files.Write(t.Context(), composed, []byte("two"), stat); err != nil {
		t.Fatal(err)
	}

	if len(paths) != 1 || paths[0] != composed || stat.Path != composed {
		t.Errorf("listed %q and read %q, want only %q", paths, stat.Path, composed)
	}
	if want := map[string]string{decomposed: "two"}; !maps.Equal(disk.files, want) {
		t.Errorf("the disk has %q, want %q", disk.files, want)
	}
}
