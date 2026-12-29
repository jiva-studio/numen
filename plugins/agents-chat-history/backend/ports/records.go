// Package ports defines the archive's storage and time sources.
package ports

import (
	"context"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/retention"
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

// Records holds the chats of a single vault.
type Records struct {
	RecordReader
	RecordWriter
	Policies
	StoreCleanup
}

// RecordReader reads the chats of a vault.
type RecordReader interface {
	ReadCatalog(context.Context) (conversation.Catalog, error)
	// ReadTurn returns the turn of the chat and the run.
	ReadTurn(ctx context.Context, chatID, runID string) (conversation.Turn, error)
	// RequestMerge makes the next ReadCatalog compare the catalog with the files of the vault.
	RequestMerge()
	// ReportSkipped names a chat with a record that cannot be read.
	ReportSkipped(chatID string, err error)
}

// RecordWriter changes the chats of the catalog it is given.
type RecordWriter interface {
	SaveTurn(context.Context, conversation.Catalog, conversation.Turn) error
	SaveName(ctx context.Context, catalog conversation.Catalog, chatID string, name conversation.Name) error
	// SaveCatalog keeps the waits of the expired chats.
	SaveCatalog(context.Context, conversation.Catalog) error
	// DeleteChat removes the files of a chat that the catalog lists as deleted.
	DeleteChat(context.Context, conversation.Catalog, string) error
}

// Policies keeps how long the chats of a vault are kept.
type Policies interface {
	ReadPolicy(context.Context) (retention.Policy, error)
	SavePolicy(context.Context, retention.Policy) error
}

// StoreCleanup fences writes until the owner completes vault-wide deletion.
type StoreCleanup interface {
	PrepareClear(context.Context) error
	FinishClear(context.Context) error
}
