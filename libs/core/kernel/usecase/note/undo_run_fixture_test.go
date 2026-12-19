package note_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/historylog"
	historydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/history"
	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/historyobjects"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwriter"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/indexfile"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/indexing"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/note"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

const (
	agentsPlugin = "md.numen.agents.tools.vault"
	heatRun      = "01JRUNHEAT0000000000000000"
	otherRun     = "01JRUNCOLD0000000000000000"
)

// undoFixture is an indexed vault whose writes through the core are recorded in a real index and a real folder of
// content files, with a clock the test moves.
type undoFixture struct {
	db      *index.DB
	vault   domain.Vault
	objects *historyobjects.Objects
	clock   *testsupport.ManualClock
	writers vaultwriter.VaultWriters
}

func openUndoFixture(t *testing.T, notes map[string]string) undoFixture {
	t.Helper()
	v := vaulttest.NewVault(t, notes)
	indexPath := indexfile.GetPath(t)
	db, err := index.Open(t.Context(), indexPath, index.DisableSync())
	if err != nil {
		t.Fatal(err)
	}
	testsupport.CloseAfter(t, db)
	scan := indexing.NewScan(vaultreader.Readers{}, db.Vaults().Repository(), db.Notes().Repository(), db.Notes().Queries(), db.Maintenance(), db.Chunks().Sources())
	if _, err := scan.Execute(t.Context(), v); err != nil {
		t.Fatal(err)
	}
	objects := historyobjects.New(filepath.Join(filepath.Dir(indexPath), "history"))
	clock := testsupport.NewClock()
	recorder := historylog.NewRecorder(db.Vaults().History(), objects, clock)
	return undoFixture{
		db: db, vault: v, objects: objects, clock: clock,
		writers: vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks(), History: recorder},
	}
}

// asAgent is the context of a host call the agent tools plugin makes for a tool call of the run.
func asAgent(ctx context.Context, run string) context.Context {
	return vaultdomain.WithRun(vaultdomain.WithCaller(ctx, agentsPlugin), run)
}

func (f undoFixture) write(ctx context.Context, t *testing.T, path, content string) {
	t.Helper()
	w, err := f.writers.OpenNoteWriter(f.vault)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(ctx, path, []byte(content), domain.FileStat{}); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func (f undoFixture) create(ctx context.Context, t *testing.T, path, content string) {
	t.Helper()
	w, err := f.writers.OpenNoteWriter(f.vault)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Create(ctx, path, []byte(content)); err != nil {
		t.Fatalf("create %s: %v", path, err)
	}
}

// writeOutside changes a file the way another program does: past the core.
func (f undoFixture) writeOutside(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(f.vault.Path, filepath.FromSlash(path)), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func (f undoFixture) read(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(f.vault.Path, filepath.FromSlash(path)))
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(raw)
}

func (f undoFixture) exists(path string) bool {
	_, err := os.Stat(filepath.Join(f.vault.Path, filepath.FromSlash(path)))
	return err == nil
}

// findInTrash returns the path, relative to the vault, of a file in the vault's trash that holds content.
func (f undoFixture) findInTrash(t *testing.T, content string) (string, bool) {
	t.Helper()
	var found string
	trash := os.DirFS(filepath.Join(f.vault.Path, note.TrashDir))
	err := fs.WalkDir(trash, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		raw, err := fs.ReadFile(trash, path)
		if err != nil {
			return err
		}
		if string(raw) == content {
			found = filepath.Join(note.TrashDir, filepath.FromSlash(path))
		}
		return nil
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	return filepath.ToSlash(found), found != ""
}

func (f undoFixture) fileEntries(t *testing.T, path string) []historydomain.Entry {
	t.Helper()
	entries, err := f.db.Vaults().History().ListFileEntries(t.Context(), f.vault.ID, path)
	if err != nil {
		t.Fatal(err)
	}
	return entries
}

func (f undoFixture) runEntries(t *testing.T, run string) []historydomain.Entry {
	t.Helper()
	entries, err := f.db.Vaults().History().ListRunEntries(t.Context(), f.vault.ID, run)
	if err != nil {
		t.Fatal(err)
	}
	return entries
}

func (f undoFixture) index(ctx context.Context, v domain.Vault, paths []string) error {
	refresh := indexing.NewRefreshFrom(indexing.RefreshDeps{
		Readers: vaultreader.Readers{}, Vaults: f.db.Vaults().Repository(), Notes: f.db.Notes().Repository(),
		Queries: f.db.Chunks().Sources(), Sources: f.db.Chunks().Sources(), Now: f.clock, Ledger: indexing.NewLedger(),
	})
	_, err := refresh.Execute(ctx, v, paths)
	return err
}

func (f undoFixture) moveFile() note.MoveFile {
	move := note.NewMove(note.MoveDeps{
		Readers: vaultreader.Readers{}, Writers: f.writers, Links: f.db.Notes().Queries(), Names: f.db.Notes().Queries(),
		Sources: f.db.Chunks().Sources(), Index: f.index, Now: f.clock, Entropy: testsupport.NewEntropy(),
	})
	return note.NewMoveFile(move, f.db.Chunks().Sources(), nil)
}

func (f undoFixture) remove() note.Remove {
	return note.NewRemove(f.writers, f.db.Notes().Queries(), f.db.Chunks().Sources(), f.db.Chunks().Sources(), f.index, nil)
}

// undoRun is the use case with the move and the removal the window uses, so a note moved back has its links
// repaired and a note the run created goes to the vault's trash.
func (f undoFixture) undoRun() *note.UndoRun {
	remove := f.remove()
	return note.NewUndoRun(note.UndoRunDeps{
		Entries:  f.db.Vaults().History(),
		Contents: f.objects,
		Readers:  vaultreader.Readers{},
		Writers:  f.writers,
		Move:     f.moveFile(),
		Remove:   note.NewRemoveFile(&remove),
	})
}

func (f undoFixture) undo(t *testing.T, run string) historydomain.UndoResult {
	t.Helper()
	res, err := f.undoRun().Execute(t.Context(), f.vault, run)
	if err != nil {
		t.Fatalf("undo of %s: %v", run, err)
	}
	return res
}
