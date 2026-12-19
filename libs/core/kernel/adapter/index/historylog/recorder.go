package historylog

import (
	"context"
	"fmt"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/history"
	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
)

// Contents keeps the content of a version under its hash.
type Contents interface {
	PutContent(ctx context.Context, content []byte) (string, error)
}

// Clock is when a write is recorded.
type Clock interface {
	Now() time.Time
}

// Recorder records each write the vault writer hands it, with the author and the agent run its context names.
type Recorder struct {
	repo     *Repository
	contents Contents
	clock    Clock
}

// NewRecorder returns a recorder whose entries carry the time of clock.
func NewRecorder(repo *Repository, contents Contents, clock Clock) *Recorder {
	return &Recorder{repo: repo, contents: contents, clock: clock}
}

// Record keeps the contents of the change, then adds its entry, so an entry never names a content that was not
// written.
func (r *Recorder) Record(ctx context.Context, change history.Change) error {
	for _, version := range []history.Version{change.Before, change.After} {
		if !version.HasContent {
			continue
		}
		if _, err := r.contents.PutContent(ctx, version.Content); err != nil {
			return fmt.Errorf("record the %s of %s: %w", change.Kind, change.Path, err)
		}
	}
	return r.repo.addEntry(ctx, change.Vault, history.Entry{
		Kind: change.Kind, Path: change.Path, PathBefore: change.PathBefore,
		HashBefore: change.Before.Hash, HashAfter: change.After.Hash,
		Caller: vaultdomain.GetCaller(ctx), Run: vaultdomain.GetRun(ctx), Time: r.clock.Now(),
	})
}
