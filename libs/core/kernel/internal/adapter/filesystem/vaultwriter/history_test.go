package vaultwriter_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/history"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwriter"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

type historyRecorder struct {
	changes []history.Change
	err     error
}

func (r *historyRecorder) Record(_ context.Context, change history.Change) error {
	r.changes = append(r.changes, change)
	return r.err
}

func (*historyRecorder) IsContentKept(_ string, size int64) bool { return size <= 16 }

func createVersion(text string) history.Version {
	content := []byte(text)
	return history.Version{Content: content, Hash: domain.HashContent(content), HasContent: true}
}

func TestHistoryRecordsOnlyContentChangesAndClassifiesMoves(t *testing.T) {
	t.Parallel()
	v := vaulttest.NewVault(t, nil)
	recorder := &historyRecorder{}
	w, err := (vaultwriter.VaultWriters{History: recorder}).Open(v)
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	for _, text := range []string{"first", "first", "second"} {
		if _, err := w.Write(ctx, "Note.md", []byte(text), domain.FileStat{}); err != nil {
			t.Fatal(err)
		}
	}
	for _, text := range []string{"second", "third"} {
		if err := w.Replace(ctx, "Note.md", strings.NewReader(text), domain.FileStat{}); err != nil {
			t.Fatal(err)
		}
	}
	for _, move := range [][2]string{
		{"Note.md", "Archive.md"},
		{"Archive.md", ".trash/Archive.md"},
		{".trash/Archive.md", ".trash/Renamed.md"},
	} {
		if err := w.Move(ctx, move[0], move[1]); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		if err := w.Remove(ctx, ".trash/Renamed.md"); err != nil {
			t.Fatal(err)
		}
	}
	moved := history.Version{Hash: domain.HashContent([]byte("third"))}
	want := []history.Change{
		{Vault: v.ID, Kind: history.KindCreate, Path: "Note.md", After: createVersion("first")},
		{Vault: v.ID, Kind: history.KindWrite, Path: "Note.md", Before: createVersion("first"), After: createVersion("second")},
		{Vault: v.ID, Kind: history.KindWrite, Path: "Note.md", Before: createVersion("second"), After: createVersion("third")},
		{Vault: v.ID, Kind: history.KindMove, PathBefore: "Note.md", Path: "Archive.md", Before: moved, After: moved},
		{Vault: v.ID, Kind: history.KindRemove, PathBefore: "Archive.md", Path: ".trash/Archive.md", Before: moved, After: moved},
		{Vault: v.ID, Kind: history.KindMove, PathBefore: ".trash/Archive.md", Path: ".trash/Renamed.md", Before: moved, After: moved},
		{Vault: v.ID, Kind: history.KindRemove, PathBefore: ".trash/Renamed.md", Path: ".trash/Renamed.md", Before: moved},
	}
	if !reflect.DeepEqual(recorder.changes, want) {
		t.Errorf("history = %+v, want %+v", recorder.changes, want)
	}
}

func TestHistoryRecordsStreamedChangesWithoutRetainedContent(t *testing.T) {
	t.Parallel()
	v := vaulttest.NewVault(t, nil)
	recorder := &historyRecorder{}
	w, err := (vaultwriter.VaultWriters{History: recorder}).Open(v)
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	if err := w.Import(ctx, "data.bin", strings.NewReader(strings.Repeat("a", 17))); err != nil {
		t.Fatal(err)
	}
	if err := w.Replace(ctx, "data.bin", strings.NewReader(strings.Repeat("b", 18)), domain.FileStat{}); err != nil {
		t.Fatal(err)
	}
	if err := w.Replace(vault.WithVaultProvider(ctx), "data.bin", strings.NewReader("remote"), domain.FileStat{}); err != nil {
		t.Fatal(err)
	}
	want := []history.Change{
		{Vault: v.ID, Kind: history.KindCreate, Path: "data.bin"},
		{Vault: v.ID, Kind: history.KindWrite, Path: "data.bin"},
	}
	if !reflect.DeepEqual(recorder.changes, want) {
		t.Errorf("history = %+v, want %+v", recorder.changes, want)
	}
}

func TestHistoryReportsOnlyRecordingErrors(t *testing.T) {
	t.Parallel()
	v := vaulttest.NewVault(t, nil)
	recorder := &historyRecorder{}
	var reports []error
	w, err := (vaultwriter.VaultWriters{
		History:     recorder,
		ReportError: func(err error) { reports = append(reports, err) },
	}).Open(v)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Create(t.Context(), "Note.md", []byte("first")); err != nil {
		t.Fatal(err)
	}
	recorder.err = errors.New("history storage unavailable")
	if _, err := w.Write(t.Context(), "Note.md", []byte("second"), domain.FileStat{}); err != nil {
		t.Fatal(err)
	}
	if len(reports) != 1 || !errors.Is(reports[0], recorder.err) {
		t.Errorf("reports = %v, want the recording error once", reports)
	}
	if err := w.Move(t.Context(), "Missing.md", "Archive/Missing.md"); err == nil {
		t.Fatal("a move of a missing file succeeded")
	}
	if len(recorder.changes) != 2 || len(reports) != 1 {
		t.Errorf("failed move produced more changes or reports: %v, %v", recorder.changes, reports)
	}
}
