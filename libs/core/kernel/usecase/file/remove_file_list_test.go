package file_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/usecase/file"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func TestRemoveFileListReportsTheVaultWhenItsIndexFails(t *testing.T) {
	p := newPhone(t, nil)
	p.putEntry(t, getGuideEntry(guideContent))
	errIndex := errors.New("the index is locked")
	var listed []string
	var completed []domain.VaultID
	remove := file.NewRemoveFileList(file.RemoveFileListDeps{
		Lists: p.lists, Index: func(context.Context, domain.Vault, []string) error { return errIndex },
		ReportFiles:    func(_ domain.VaultID, paths []string) { listed = append(listed, paths...) },
		ReportComplete: func(_ context.Context, v domain.Vault) { completed = append(completed, v.ID) },
	})
	if isListing, err := remove.IsListing(t.Context(), p.vault, cloudProvider); err != nil || !isListing {
		t.Fatalf("the provider lists files: %v (%v), want true", isListing, err)
	}

	paths, err := remove.Remove(t.Context(), p.vault, cloudProvider)
	if err != nil {
		t.Fatal(err)
	}
	if err := remove.Report(t.Context(), p.vault, paths); !errors.Is(err, errIndex) {
		t.Fatalf("err = %v, want the failure of the index", err)
	}

	if isListing, err := remove.IsListing(t.Context(), p.vault, cloudProvider); err != nil || isListing {
		t.Errorf("the provider lists files after the removal: %v (%v), want false", isListing, err)
	}
	if !slices.Equal(listed, []string{guidePath}) || !slices.Equal(completed, []domain.VaultID{p.vault.ID}) {
		t.Errorf("the reports are %q and %q, want %s and the vault", listed, completed, guidePath)
	}
}
