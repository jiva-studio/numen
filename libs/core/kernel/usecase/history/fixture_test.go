package history_test

import (
	"context"
	"errors"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index"
	historydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/history"
	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/historyobjects"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwriter"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/indexfile"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/history"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/indexing"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/note"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

const (
	agentsPlugin = "md.numen.agents.tools.vault"
	syncPlugin   = "md.numen.tools.sync"
	heatRun      = "01JRUNHEAT0000000000000000"
	otherRun     = "01JRUNCOLD0000000000000000"
)

// historyFixture is an indexed vault whose writes through the core are recorded in a real index and a real
// folder of content files, with a clock the test moves.
type historyFixture struct {
	db         *index.DB
	vault      domain.Vault
	historyDir string
	objects    *historyobjects.Objects
	clock      *testsupport.ManualClock
	writers    vaultwriter.VaultWriters
}

func openHistoryFixture(t *testing.T, notes map[string]string) historyFixture {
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
	historyDir := filepath.Join(filepath.Dir(indexPath), "history")
	objects := historyobjects.New(historyDir)
	clock := testsupport.NewClock()
	record := history.NewRecordChange(db.Vaults().History(), objects, clock)
	return historyFixture{
		db: db, vault: v, historyDir: historyDir, objects: objects, clock: clock,
		writers: vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks(), History: record},
	}
}

// asAgent is the context of a host call the agent tools plugin makes for a tool call of the run.
func asAgent(ctx context.Context, run string) context.Context {
	return vaultdomain.WithRun(vaultdomain.WithCaller(ctx, agentsPlugin), run)
}

func (f historyFixture) write(ctx context.Context, t *testing.T, path, content string) {
	t.Helper()
	w, err := f.writers.OpenNoteWriter(f.vault)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(ctx, path, []byte(content), domain.FileStat{}); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func (f historyFixture) create(ctx context.Context, t *testing.T, path, content string) {
	t.Helper()
	w, err := f.writers.OpenNoteWriter(f.vault)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Create(ctx, path, []byte(content)); err != nil {
		t.Fatalf("create %s: %v", path, err)
	}
}

func (f historyFixture) move(ctx context.Context, t *testing.T, from, to string) {
	t.Helper()
	w, err := f.writers.OpenFileMover(f.vault)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Move(ctx, from, to); err != nil {
		t.Fatalf("move %s to %s: %v", from, to, err)
	}
}

// writeOutside changes a file the way another program does: past the core.
func (f historyFixture) writeOutside(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(f.vault.Path, filepath.FromSlash(path)), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func (f historyFixture) read(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(f.vault.Path, filepath.FromSlash(path)))
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(raw)
}

func (f historyFixture) exists(path string) bool {
	_, err := os.Stat(filepath.Join(f.vault.Path, filepath.FromSlash(path)))
	return err == nil
}

// findInTrash returns the path, relative to the vault, of a file in the vault's trash that holds content.
func (f historyFixture) findInTrash(t *testing.T, content string) (string, bool) {
	t.Helper()
	var found string
	trash := filepath.Join(f.vault.Path, note.TrashDir)
	err := filepath.WalkDir(trash, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if string(raw) == content {
			found, _ = filepath.Rel(f.vault.Path, path)
		}
		return nil
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	return filepath.ToSlash(found), found != ""
}

func (f historyFixture) fileEntries(t *testing.T, path string) []historydomain.Entry {
	t.Helper()
	entries, err := f.db.Vaults().History().ListFileEntries(t.Context(), f.vault.ID, path)
	if err != nil {
		t.Fatal(err)
	}
	return entries
}

func (f historyFixture) runEntries(t *testing.T, run string) []historydomain.Entry {
	t.Helper()
	entries, err := f.db.Vaults().History().ListRunEntries(t.Context(), f.vault.ID, run)
	if err != nil {
		t.Fatal(err)
	}
	return entries
}

func (f historyFixture) readContent(t *testing.T, hash string) string {
	t.Helper()
	raw, err := f.objects.ReadContent(t.Context(), hash)
	if err != nil {
		t.Fatalf("read content %s: %v", hash, err)
	}
	return string(raw)
}

func (f historyFixture) isContentKept(t *testing.T, hash string) bool {
	t.Helper()
	_, err := f.objects.ReadContent(t.Context(), hash)
	if errors.Is(err, historydomain.ErrContentNotKept) {
		return false
	}
	if err != nil {
		t.Fatal(err)
	}
	return true
}

// getHistorySize is the bytes the content files take on disk.
func (f historyFixture) getHistorySize(t *testing.T) int64 {
	t.Helper()
	var size int64
	err := filepath.WalkDir(f.historyDir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		size += info.Size()
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return size
}

func (f historyFixture) index(ctx context.Context, v domain.Vault, paths []string) error {
	refresh := indexing.NewRefreshFrom(indexing.RefreshDeps{
		Readers: vaultreader.Readers{}, Vaults: f.db.Vaults().Repository(), Notes: f.db.Notes().Repository(),
		Queries: f.db.Chunks().Sources(), Sources: f.db.Chunks().Sources(), Now: f.clock, Ledger: indexing.NewLedger(),
	})
	_, err := refresh.Execute(ctx, v, paths)
	return err
}

func (f historyFixture) moveFile() note.MoveFile {
	move := note.NewMove(note.MoveDeps{
		Readers: vaultreader.Readers{}, Writers: f.writers, Links: f.db.Notes().Queries(), Names: f.db.Notes().Queries(),
		Sources: f.db.Chunks().Sources(), Index: f.index, Now: f.clock, Entropy: testsupport.NewEntropy(),
	})
	return note.NewMoveFile(move, f.db.Chunks().Sources(), nil)
}

func (f historyFixture) remove() note.Remove {
	return note.NewRemove(f.writers, f.db.Notes().Queries(), f.db.Chunks().Sources(), f.db.Chunks().Sources(), f.index, nil)
}

// getProse is text of about three kilobytes that gzip cannot shrink much, different for every seed.
func getProse(seed uint64) string {
	words := []string{"heat", "cold", "flow", "body", "warm", "noon", "steam", "frost", "river", "stone", "field", "light"}
	random := rand.New(rand.NewPCG(seed, seed+1))
	var b strings.Builder
	for b.Len() < 3000 {
		b.WriteString(words[random.IntN(len(words))])
		b.WriteString(strings.Repeat("x", random.IntN(4)))
		b.WriteByte(' ')
	}
	return b.String()
}
