package historylog_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/historylog"
	historydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/history"
	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/historyobjects"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwriter"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/indexfile"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

const (
	agentsPlugin = "md.numen.agents.tools.vault"
	// mirrorPlugin stands for a plugin whose manifest declares the capability vault.provider.
	mirrorPlugin = "org.example.mirror"
	heatRun      = "01JRUNHEAT0000000000000000"
)

// historyFixture is a vault whose writes through the vault writer are recorded in a real index and a real folder
// of content files, with a clock the test moves.
type historyFixture struct {
	db      *index.DB
	vault   domain.Vault
	objects *historyobjects.Objects
	clock   *testsupport.ManualClock
	limits  *testsupport.HistoryLimits
	writers vaultwriter.VaultWriters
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
	clock := testsupport.NewClock()
	objects := historyobjects.New(filepath.Join(filepath.Dir(indexPath), "history"), clock)
	limits := testsupport.NewHistoryLimits()
	recorder := historylog.NewRecorder(db.Vaults().History(), objects, clock, testsupport.NewEntropy(), limits)
	return historyFixture{
		db: db, vault: v, objects: objects, clock: clock, limits: limits,
		writers: vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks(), History: recorder},
	}
}

func asAgent(ctx context.Context, run string) context.Context {
	return vaultdomain.WithChangeSet(vaultdomain.WithCaller(ctx, agentsPlugin), run)
}

func asVaultProvider(ctx context.Context) context.Context {
	return vaultdomain.WithVaultProvider(vaultdomain.WithCaller(ctx, mirrorPlugin))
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

func (f historyFixture) writeOutside(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(f.vault.Path, filepath.FromSlash(path)), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func (f historyFixture) fileEntries(t *testing.T, path string) []historydomain.Entry {
	t.Helper()
	entries, err := f.db.Vaults().History().ListFileEntries(t.Context(), f.vault.ID, path)
	if err != nil {
		t.Fatal(err)
	}
	return entries
}

func (f historyFixture) changeSetEntries(t *testing.T, run string) []historydomain.Entry {
	t.Helper()
	entries, err := f.db.Vaults().History().ListChangeSetEntries(t.Context(), f.vault.ID, run)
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
