package vaultnames_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/vaultnames"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

const (
	renamedComposed   string = "\u0419огурт.md"
	renamedDecomposed string = "\u0418\u0306огурт.md"
	missingComposed   string = "\u0419од.md"
)

// changingVault is a vault that somebody changes once, after the first of several pages of its feed was read.
type changingVault struct {
	ports.Files
	change func()
}

func (v *changingVault) ListFileChanges(ctx context.Context, q host.FileChangeQuery) (host.FileChangePage, error) {
	page, err := v.Files.ListFileChanges(ctx, q)
	if page.HasMore && v.change != nil {
		change := v.change
		v.change = nil
		change()
	}
	return page, err
}

func newVaultOfTwoPages() *hosttest.Vault {
	vault := hosttest.New(string(vaultID))
	vault.WriteFile(decomposed, "milk")
	for i := range 1100 {
		vault.WriteFile(fmt.Sprintf("%04d.md", i), "bread")
	}
	return vault
}

func TestFiles_FindsAFileRenamedWhileTheNamesAreRead(t *testing.T) {
	vault := newVaultOfTwoPages()
	files := vaultnames.New().GetFiles(vaultID, &changingVault{Files: vault.With(vaultID), change: func() {
		if _, err := vault.MoveFile(t.Context(), decomposed, renamedDecomposed, nil); err != nil {
			t.Error(err)
		}
	}})

	content, stat, err := files.Read(t.Context(), renamedComposed)

	if err != nil || string(content) != "milk" || stat.Path != renamedComposed {
		t.Errorf("read = %q at %q, %v, want milk at %q", content, stat.Path, err, renamedComposed)
	}
}

func TestFiles_ForgetsTheNameOfAFileRemovedWhileTheNamesAreRead(t *testing.T) {
	vault := newVaultOfTwoPages()
	files := vaultnames.New().GetFiles(vaultID, &changingVault{Files: vault.With(vaultID), change: func() {
		vault.Remove(decomposed)
		vault.WriteFile(composed, "tea")
	}})
	if _, err := files.StatFile(t.Context(), missingComposed); !errors.Is(err, host.ErrNotExist) {
		t.Fatalf("stat of a missing file = %v, want %v", err, host.ErrNotExist)
	}

	content, _, err := files.Read(t.Context(), composed)

	if err != nil || string(content) != "tea" {
		t.Errorf("read = %q, %v, want tea", content, err)
	}
}

func TestFiles_ReadsTheNamesAgainWhenARemovalIsDroppedFromTheFeedWhileTheyAreRead(t *testing.T) {
	vault := newVaultOfTwoPages()
	files := vaultnames.New().GetFiles(vaultID, &changingVault{Files: vault.With(vaultID), change: func() {
		vault.Remove(decomposed)
		vault.WriteFile(composed, "tea")
		vault.TrimRemovals()
	}})
	if _, err := files.StatFile(t.Context(), missingComposed); !errors.Is(err, host.ErrNotExist) {
		t.Fatalf("stat of a missing file = %v, want %v", err, host.ErrNotExist)
	}

	content, _, err := files.Read(t.Context(), composed)

	if err != nil || string(content) != "tea" {
		t.Errorf("read = %q, %v, want tea", content, err)
	}
}
