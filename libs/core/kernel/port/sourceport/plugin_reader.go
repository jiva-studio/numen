package sourceport

import (
	"context"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// PluginReader reads the current source from its owner at the expected text hash.
type PluginReader interface {
	ReadPluginSource(ctx context.Context, v domain.Vault, path, hash string) (source.PluginText, error)
}
