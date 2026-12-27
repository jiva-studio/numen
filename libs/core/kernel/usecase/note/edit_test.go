package note_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwriter"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/note"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/markdown"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
)

var errDiskGone = errors.New("the disk did not answer")

// brokenReaders is a vault on disk whose reader answers with the errors it is
// given.
type brokenReaders struct {
	open error
	read error
	stat error
}

func (b brokenReaders) Open(v domain.Vault) (vaultport.VaultReader, error) {
	if b.open != nil {
		return nil, b.open
	}
	inner, err := vaultreader.Readers{}.Open(v)
	if err != nil {
		return nil, err
	}
	return brokenReader{VaultReader: inner, on: b}, nil
}

type brokenReader struct {
	vaultport.VaultReader
	on brokenReaders
}

func (r brokenReader) StatFile(ctx context.Context, path string) (domain.FileStat, error) {
	if r.on.stat != nil {
		return domain.FileStat{}, r.on.stat
	}
	return r.VaultReader.StatFile(ctx, path)
}

func (r brokenReader) Read(ctx context.Context, path string) ([]byte, error) {
	if r.on.read != nil {
		return nil, r.on.read
	}
	return r.VaultReader.Read(ctx, path)
}

// brokenWriters is a vault on disk whose writers answer with the errors they
// are given.
type brokenWriters struct {
	vaultwriter.VaultWriters
	hold error
	open error
}

func (b brokenWriters) OpenNoteWriter(v domain.Vault) (vaultport.NoteWriter, error) {
	if b.open != nil {
		return nil, b.open
	}
	return b.VaultWriters.OpenNoteWriter(v)
}

func (b brokenWriters) Lock(ctx context.Context, v domain.Vault) (func(), error) {
	if b.hold != nil {
		return nil, b.hold
	}
	return b.VaultWriters.Lock(ctx, v)
}

func titleHeat(d *markdown.Document) error { return d.Frontmatter().SetTitle("Heat") }

func (c changeFixture) exists(path string) bool {
	_, err := os.Stat(filepath.Join(c.vault.Path, filepath.FromSlash(path)))
	return err == nil
}

func (c changeFixture) overwrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(c.vault.Path, filepath.FromSlash(path)), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestAnEditThatCannotReachTheVaultChangesNothing(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		readers vaultport.VaultReaders
		writers note.NoteWriter
	}{
		{"the write lock fails", vaultreader.Readers{}, brokenWriters{VaultWriters: vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}, hold: errDiskGone}},
		{"the vault will not open for reading", brokenReaders{open: errDiskGone}, vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}},
		{"the vault will not open for writing", vaultreader.Readers{}, brokenWriters{VaultWriters: vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}, open: errDiskGone}},
		{"the note will not read", brokenReaders{read: errDiskGone}, vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}},
		{"the file stat will not read", brokenReaders{stat: errDiskGone}, vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c := openChangeFixture(t, map[string]string{"Heat.md": "# Heat\n"})

			content, err := note.NewEdit(tc.readers, tc.writers, c.index, testsupport.NewClock(), testsupport.NewEntropy()).
				Apply(t.Context(), c.vault, "Heat.md", titleHeat)

			if !errors.Is(err, errDiskGone) {
				t.Errorf("want the error the vault gave, got %v", err)
			}
			if !content.IsZero() {
				t.Errorf("a fingerprint came back for a write that never landed: %+v", content)
			}
			if body := c.read(t, "Heat.md"); body != "# Heat\n" {
				t.Errorf("the note was written anyway:\n%s", body)
			}
		})
	}
}
