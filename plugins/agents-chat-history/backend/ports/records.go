// Package ports defines the archive's storage and time sources.
package ports

import (
	"context"
	"time"

	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
)

// Clock supplies timestamps for changes to the archive.
type Clock interface {
	Now() time.Time
	StartTimer(time.Duration) <-chan time.Time
}

// Records holds the turns and the catalog of a single vault.
// Turn positions are zero-based.
type Records interface {
	ReadCatalog(context.Context) (conversation.Catalog, error)
	ReadTurn(context.Context, string, int, bool) (conversation.Turn, error)
	ReadPart(context.Context, string, int, int) (string, error)
	SaveTurn(context.Context, conversation.Catalog, int, conversation.Turn) error
	DeleteChat(context.Context, conversation.Catalog, string) error
}

// StoreCleanup fences writes until the owner completes vault-wide deletion.
type StoreCleanup interface {
	PrepareClear(context.Context) error
	FinishClear(context.Context) error
}
