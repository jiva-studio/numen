// Package ports defines the archive's storage and time sources.
package ports

import (
	"context"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
)

// Clock supplies timestamps for changes to the archive.
type Clock interface {
	Now() time.Time
	StartTimer(time.Duration) <-chan time.Time
}

// VaultList gives the complete host registry, including closed and missing vaults.
type VaultList interface {
	GetVaultList(context.Context) ([]host.VaultEntry, error)
}

// Records holds the turns and the catalog of a single vault.
// Turn positions are zero-based.
type Records interface {
	ReadCatalog(context.Context) (conversation.Catalog, error)
	ReadTurn(context.Context, string, int) (conversation.Turn, error)
	SaveTurn(context.Context, conversation.Catalog, int, conversation.Turn) error
	DeleteChat(context.Context, conversation.Catalog, string) error
	// ReportSkipped names a chat that expiry leaves in place because its record cannot be read.
	ReportSkipped(chatID string, err error)
}

// StoreCleanup fences writes until the owner completes vault-wide deletion.
type StoreCleanup interface {
	PrepareClear(context.Context) error
	FinishClear(context.Context) error
}
