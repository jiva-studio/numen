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
}

// Records holds the turns and the catalogue of a single vault.
// Turn positions are zero-based.
type Records interface {
	ReadCatalogue(context.Context) (conversation.Catalogue, error)
	ReadTurn(context.Context, string, int, bool) (conversation.Turn, error)
	SaveTurn(context.Context, conversation.Catalogue, int, conversation.Turn) error
	DeleteChat(context.Context, conversation.Catalogue, string) error
}
