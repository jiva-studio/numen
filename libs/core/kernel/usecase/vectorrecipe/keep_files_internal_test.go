package vectorrecipe

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/vector"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

type fileVaults []domain.Vault

func (v fileVaults) List() ([]domain.Vault, error) { return v, nil }

type recordingReader struct {
	reads []domain.VaultID
}

func (r *recordingReader) Execute(_ context.Context, v domain.Vault) ([]error, error) {
	r.reads = append(r.reads, v.ID)
	if v.ID == "work" {
		return []error{vector.ErrDamagedFile}, errVectorStorage
	}
	return nil, nil
}

func TestKeepFilesContinuesAfterVaultErrors(t *testing.T) {
	reader := &recordingReader{}
	var writes, cleans []domain.VaultID
	write := func(_ context.Context, v domain.Vault) error {
		writes = append(writes, v.ID)
		return errVectorStorage
	}
	clean := func(_ context.Context, v domain.Vault) error {
		cleans = append(cleans, v.ID)
		return vector.ErrNewerFile
	}
	keep := NewKeepFiles(fileVaults{{ID: "work"}, {ID: "home"}}, reader, write, clean, nil)
	var reports []error
	report := func(err error) { reports = append(reports, err) }
	keep.keepAll(t.Context(), false, report)
	if len(writes) != 0 || len(cleans) != 0 || len(reports) != 2 {
		t.Fatalf("read pass wrote %v, cleaned %v, reported %v", writes, cleans, reports)
	}
	reports = nil
	reader.reads = nil
	keep.keepAll(t.Context(), true, report)
	want := []domain.VaultID{"work", "home"}
	if !slices.Equal(reader.reads, want) || !slices.Equal(writes, want) || !slices.Equal(cleans, want) {
		t.Errorf("reads = %v, writes = %v, cleans = %v, want both vaults", reader.reads, writes, cleans)
	}
	if len(reports) != 3 || !errors.Is(reports[0], vector.ErrDamagedFile) || !errors.Is(reports[1], errVectorStorage) ||
		!errors.Is(reports[2], errVectorStorage) || !errors.Is(reports[2], vector.ErrNewerFile) {
		t.Errorf("reports = %v, want skipped file, read failure and both write failures", reports)
	}
}

func TestWakeCoalescesVectorNotifications(t *testing.T) {
	keep := NewKeepFiles(nil, nil, nil, nil, nil)
	keep.Wake("work", "other")
	if len(keep.wake) != 0 {
		t.Error("received a wake for other data")
	}
	keep.Wake("work", vector.DataID)
	keep.Wake("home", vector.DataID)
	if len(keep.wake) != 1 {
		t.Errorf("wakes = %d, want one", len(keep.wake))
	}
}

func TestFinalWriteUsesAnIndependentDeadline(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	keep := NewKeepFiles(fileVaults{{ID: "work"}}, nil, func(ctx context.Context, _ domain.Vault) error {
		if _, ok := ctx.Deadline(); !ok {
			t.Error("missing deadline")
		}
		if ctx.Err() != nil {
			t.Errorf("write context = %v, want active context", ctx.Err())
		}
		return errVectorStorage
	}, nil, nil)
	if err := keep.WriteLeaving(ctx); !errors.Is(err, errVectorStorage) {
		t.Errorf("WriteLeaving = %v, want storage failure", err)
	}
}
