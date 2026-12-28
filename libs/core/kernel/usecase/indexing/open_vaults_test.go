package indexing_test

import (
	"errors"
	"io"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/indexing"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func TestIndexVault_OpensAVaultOnceForConcurrentCalls(t *testing.T) {
	t.Parallel()
	vaults, v, openings := newOpenVaults(t)

	var walks sync.WaitGroup
	for range 8 {
		walks.Go(func() {
			if err := vaults.IndexVault(t.Context(), v); err != nil {
				t.Error(err)
			}
		})
	}
	walks.Wait()

	if got := openings.Load(); got != 1 {
		t.Errorf("the vault was opened %d times", got)
	}
}

func TestIndexVault_ReadsNothingAfterClose(t *testing.T) {
	t.Parallel()
	vaults, v, _ := newOpenVaults(t)

	vaults.CloseAndWait()

	if err := vaults.IndexVault(t.Context(), v); !errors.Is(err, indexing.ErrClosing) {
		t.Errorf("IndexVault after the close returned %v", err)
	}
}

func newOpenVaults(t *testing.T) (*indexing.OpenVaults[*scanIndex], domain.Vault, *atomic.Int32) {
	t.Helper()
	db, v := openIndexedVault(t, getLeaf())
	var openings atomic.Int32
	vaults := &indexing.OpenVaults[*scanIndex]{
		CreateOpener: func(db *scanIndex) *indexing.VaultOpener {
			openings.Add(1)
			return newOpener(db, vaultreader.Readers{}, newManualWatcher())
		},
		Index: db, RecordVault: func(domain.Vault) {}, Out: io.Discard,
	}
	t.Cleanup(vaults.CloseAndWait)
	return vaults, v, &openings
}
