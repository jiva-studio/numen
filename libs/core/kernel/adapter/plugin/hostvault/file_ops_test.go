package hostvault

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/derivedfile"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwriter"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/file"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/note"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

const syncer = "md.numen.syncer"

type fileOpsIndex struct{}

func (fileOpsIndex) GetSourcesUnder(context.Context, domain.VaultID, string) ([]domain.FileStat, error) {
	return nil, nil
}

func (fileOpsIndex) ReleaseVersions(context.Context, domain.VaultID, string) error { return nil }

func (fileOpsIndex) MoveVersions(context.Context, domain.VaultID, string, string) error {
	return nil
}

func fileOpsVault(t *testing.T, files map[string]string) (*vault.Access, domain.Vault) {
	t.Helper()
	v := vaulttest.NewVault(t, files)
	writers := vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}
	stat := file.NewHashFile(vaultreader.Readers{}, writers)
	index := func(context.Context, domain.Vault, []string) error { return nil }
	scan := file.NewScanFiles(index)
	stores := derivedfile.PluginStores{}
	remove := note.NewRemove(writers, nil, fileOpsIndex{}, fileOpsIndex{}, index, nil)
	return NewAccess(
		Session{GetCurrent: func() (domain.Vault, bool) { return v, true }},
		Files{Stat: stat, Bytes: file.NewReadBytes(vaultreader.Readers{}, stat)},
		Writer{
			Index:  scan,
			Place:  file.NewPlaceStaged(stat, scan, writers),
			Move:   note.NewMoveChecked(note.MoveFile{}, vaultreader.Readers{}),
			Remove: note.NewRemoveChecked(note.NewRemoveFile(&remove), vaultreader.Readers{}),
			StoreReaders: func(v domain.Vault, pluginID string) (vault.StoreReader, error) {
				return stores.OpenWriter(v, pluginID)
			},
			StoreWriters: func(v domain.Vault, pluginID string) (vault.StoreWriter, error) {
				return stores.OpenWriter(v, pluginID)
			},
		},
		Lookups{}, Arranger{}, Stores{},
	), v
}

func stage(t *testing.T, v domain.Vault, name, content string) {
	t.Helper()
	stores := derivedfile.PluginStores{}
	writer, err := stores.OpenWriter(v, syncer)
	if err != nil {
		t.Fatal(err)
	}
	if err := writer.Write(t.Context(), name, []byte(content)); err != nil {
		t.Fatal(err)
	}
}

func isStaged(t *testing.T, v domain.Vault, name string) bool {
	t.Helper()
	reader, err := derivedfile.PluginStores{}.OpenWriter(v, syncer)
	if err != nil {
		t.Fatal(err)
	}
	_, err = reader.Read(t.Context(), name)
	return err == nil
}

func TestPlaceFileMovesTheFileOutOfTheStoreFolderOfThePlugin(t *testing.T) {
	access, v := fileOpsVault(t, nil)
	stage(t, v, "ab.part", "the whole file")

	if _, err := access.Ops.PlaceFile(t.Context(), syncer, "ab.part", "Delta.pdf", domain.HashContent([]byte("other")), nil); !errors.Is(err, plugin.ErrHashMismatch) {
		t.Fatalf("the placement of another hash was %v, want ErrHashMismatch", err)
	}
	if !isStaged(t, v, "ab.part") {
		t.Error("a refused placement removed the staged file")
	}

	hash := domain.HashContent([]byte("the whole file"))
	stat, err := access.Ops.PlaceFile(t.Context(), syncer, "ab.part", "Delta.pdf", hash, nil)
	if err != nil {
		t.Fatal(err)
	}
	if stat.Path != "Delta.pdf" || stat.Hash != hash || stat.Size != 14 {
		t.Errorf("the stat was %+v, want the path, the hash and the size of the placed file", stat)
	}
	if got, err := os.ReadFile(filepath.Join(v.Path, "Delta.pdf")); err != nil || string(got) != "the whole file" {
		t.Errorf("the placed file has %q (%v)", got, err)
	}
	if isStaged(t, v, "ab.part") {
		t.Error("the staged file is still in the store after the placement")
	}
}

func TestTheFileCallsUseTheVaultOfTheSession(t *testing.T) {
	const path = "Maps/Delta.pdf"
	access, v := fileOpsVault(t, map[string]string{path: "0123456789"})

	content, stat, err := access.Ranges.ReadFileRange(t.Context(), path, 3, 4)
	if err != nil || string(content) != "3456" || stat.Path != path {
		t.Errorf("the range was %q of %+v (%v), want 3456 of %s", content, stat, err, path)
	}
	if _, err := access.Ops.MoveFile(t.Context(), "Gone.pdf", "B.pdf", nil); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a move of a missing path was %v, want fs.ErrNotExist", err)
	}
	if _, err := access.Ops.RemoveFile(t.Context(), "Gone.pdf", nil); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a removal of a missing path was %v, want fs.ErrNotExist", err)
	}
	if count, err := access.Ops.RemoveFile(t.Context(), path, &stat); err != nil || count != 1 {
		t.Errorf("remove returned %d, %v, want one file", count, err)
	}
	if _, err := os.Stat(filepath.Join(v.Path, path)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("stat of the removed file = %v, want no file", err)
	}
}

func TestPlaceFileOfAFileThatIsNotStagedOrOutsideTheStoreFolderOfThePluginIsRefused(t *testing.T) {
	access, v := fileOpsVault(t, map[string]string{"Secret.txt": "s"})
	stage(t, v, "ab.part", "x")
	hash := domain.HashContent([]byte("x"))

	if _, err := access.Ops.PlaceFile(t.Context(), syncer, "none.part", "A.bin", hash, nil); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a file that is not staged was %v, want fs.ErrNotExist", err)
	}
	for _, name := range []string{"../../Secret.txt", "sub/ab.part", ".hidden"} {
		if _, err := access.Ops.PlaceFile(t.Context(), syncer, name, "B.bin", hash, nil); err == nil {
			t.Errorf("the staged name %q was placed", name)
		}
	}
	if _, err := access.Ops.PlaceFile(t.Context(), "md.numen.other", "ab.part", "C.bin", hash, nil); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a file staged by another plugin was placed: %v", err)
	}
}
