package history_test

import (
	"context"
	"errors"
	"io/fs"
	"math/rand/v2"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/historylog"
	historydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/history"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/historyobjects"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwriter"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/indexfile"
	"github.com/jiva-studio/numen/libs/core/kernel/port/machineport"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// historyFixture is a vault whose writes through the core are recorded in a real index and a real folder of
// content files, with a clock the test moves.
type historyFixture struct {
	db         *index.DB
	indexPath  string
	vault      domain.Vault
	historyDir string
	objects    *historyobjects.Objects
	clock      *testsupport.ManualClock
	writers    vaultwriter.VaultWriters
}

func openHistoryFixture(t *testing.T, notes map[string]string) historyFixture {
	t.Helper()
	return openHistoryFixtureWith(t, notes, testsupport.NewEntropy())
}

func openHistoryFixtureWith(t *testing.T, notes map[string]string, entropy machineport.Entropy) historyFixture {
	t.Helper()
	v := vaulttest.NewVault(t, notes)
	indexPath := indexfile.GetPath(t)
	db, err := index.Open(t.Context(), indexPath, index.DisableSync())
	if err != nil {
		t.Fatal(err)
	}
	testsupport.CloseAfter(t, db)
	historyDir := filepath.Join(filepath.Dir(indexPath), "history")
	clock := testsupport.NewClock()
	objects := historyobjects.New(historyDir, clock)
	recorder := historylog.NewRecorder(db.Vaults().History(), objects, clock, entropy, testsupport.NewHistoryLimits())
	return historyFixture{
		db: db, indexPath: indexPath, vault: v, historyDir: historyDir, objects: objects, clock: clock,
		writers: vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks(), History: recorder},
	}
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

func (f historyFixture) fileEntries(t *testing.T, path string) []historydomain.Entry {
	t.Helper()
	entries, err := f.db.Vaults().History().ListFileEntries(t.Context(), f.vault.ID, path)
	if err != nil {
		t.Fatal(err)
	}
	return entries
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
