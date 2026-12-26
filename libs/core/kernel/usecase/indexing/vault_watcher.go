package indexing

import (
	"context"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/vaultreading"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// VaultWatcher follows one vault for changes the application did not make. The
// filesystem is one implementation; a channel a test writes to is another.
type VaultWatcher interface {
	// WatchVault reports what changes in the vault until ctx is done. Which kind each path is comes from a
	// stat of it.
	WatchVault(ctx context.Context, v domain.Vault) (vaultreading.VaultWatch, error)
}
