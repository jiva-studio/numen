package indexing_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultconfig"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/indexing"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// what was stored, but in how many pieces.
type groupedWrites struct {
	groups [][]string
}

func (g *groupedWrites) Save(_ context.Context, _ domain.VaultID, notes []domain.NoteChunks) error {
	paths := make([]string, len(notes))
	for i, n := range notes {
		paths[i] = n.Note.FileStat.Path
	}
	g.groups = append(g.groups, paths)
	return nil
}

func (g *groupedWrites) Remove(context.Context, domain.VaultID, []string) error { return nil }

type countedMeasurements struct{ n int }

func (c *countedMeasurements) ReportChanges(context.Context) error { c.n++; return nil }

// TestNotesAreWrittenInGroups. A scan's result does not report the number of
// writes, so the test asserts it directly.
func TestNotesAreSavedInGroups(t *testing.T) {
	t.Parallel()
	const notes = 600
	v := vaulttest.GenerateVault(t, notes)
	content := &groupedWrites{}
	db := openIndex(t)

	scan := indexing.NewScan(vaultreader.Readers{}, db.Vaults().Repository(), content, db.Notes().Queries(), &countedMeasurements{}, db.Chunks().Sources())
	res, err := scan.Execute(t.Context(), v)
	if err != nil {
		t.Fatal(err)
	}

	if res.Indexed != notes {
		t.Fatalf("indexed %d of %d", res.Indexed, notes)
	}
	if len(content.groups) != 2 {
		t.Errorf("wrote %d groups, want 2 — %d notes should not be %d transactions",
			len(content.groups), notes, len(content.groups))
	}
	observed := 0
	for _, group := range content.groups {
		if len(group) > 500 {
			t.Errorf("a group held %d notes: a vault of long files would be read into memory whole", len(group))
		}
		observed += len(group)
	}
	if observed != notes {
		t.Errorf("%d notes reached the index, want %d", observed, notes)
	}
}

// TestScanWrites_LongNoteClosesBatchEarly covers the size bound. No other test
// or benchmark uses a vault of long files.
func TestScanWrites_LongNoteClosesBatchEarly(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	const notes, each = 12, 1 << 20
	body := strings.Repeat("entropy thermodynamics observer ", each/32)
	for i := range notes {
		name := filepath.Join(root, fmt.Sprintf("transcript-%02d.md", i))
		if err := os.WriteFile(name, []byte("# Transcript\n\n"+body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cfg, err := vaultconfig.Initialize(root, vaultconfig.DefaultServiceDir, testsupport.GetEpoch())
	if err != nil {
		t.Fatal(err)
	}
	v := domain.Vault{ID: domain.VaultID(cfg.ID), Name: "transcripts", Path: root}

	content := &groupedWrites{}
	db := openIndex(t)
	scan := indexing.NewScan(vaultreader.Readers{}, db.Vaults().Repository(), content, db.Notes().Queries(), &countedMeasurements{}, db.Chunks().Sources())
	if _, err := scan.Execute(t.Context(), v); err != nil {
		t.Fatal(err)
	}

	if len(content.groups) < 2 {
		t.Fatalf("%d notes of a megabyte each were written in %d group(s): the size bound never closed one",
			notes, len(content.groups))
	}
	if len(content.groups[0]) > 9 {
		t.Errorf("the first group held %d megabytes before it was written", len(content.groups[0]))
	}
}
