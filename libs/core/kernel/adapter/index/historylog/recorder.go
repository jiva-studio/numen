package historylog

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/jiva-studio/numen/libs/shared/note/ulid"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/history"
	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
)

// Contents keeps the content of a version under its hash.
type Contents interface {
	RunLocked(ctx context.Context, run func() error) error
	PutContent(ctx context.Context, content []byte) (string, error)
}

// Limits are the limits of the history in force when a write is recorded.
type Limits interface {
	GetLimits() history.Limits
}

// Clock is when a write is recorded.
type Clock interface {
	Now() time.Time
}

// Recorder records each write the vault writer hands it, with the author and the change set its context names.
type Recorder struct {
	repo     *Repository
	contents Contents
	clock    Clock
	limits   Limits
	ids      ulid.Generator
}

// NewRecorder returns a recorder whose entries carry the time of clock and a ULID drawn from entropy, and that keeps
// the contents and merges the saves within the limits in force.
func NewRecorder(repo *Repository, contents Contents, clock Clock, entropy io.Reader, limits Limits) *Recorder {
	return &Recorder{repo: repo, contents: contents, clock: clock, limits: limits, ids: ulid.NewGenerator(entropy)}
}

// IsContentKept reports whether the content of the file at the path with size bytes is kept.
func (r *Recorder) IsContentKept(path string, size int64) bool {
	return history.IsContentKept(path, size, r.limits.GetLimits().MaxContentSize)
}

// Record keeps the contents of the change, then adds its entry, so an entry never names a content that was not
// written.
func (r *Recorder) Record(ctx context.Context, change history.Change) error {
	if err := r.contents.RunLocked(ctx, func() error { return r.record(ctx, change) }); err != nil {
		return fmt.Errorf("record the %s of %s: %w", change.Kind, change.Path, err)
	}
	return nil
}

func (r *Recorder) record(ctx context.Context, change history.Change) error {
	for _, version := range []history.Version{change.Before, change.After} {
		if !version.HasContent {
			continue
		}
		if _, err := r.contents.PutContent(ctx, version.Content); err != nil {
			return err
		}
	}
	now := r.clock.Now()
	uid, err := r.ids.NewID(now)
	if err != nil {
		return err
	}
	return r.repo.addEntry(ctx, change.Vault, history.Entry{
		Kind: change.Kind, Path: change.Path, PathBefore: change.PathBefore,
		HashBefore: change.Before.Hash, HashAfter: change.After.Hash,
		Caller: vaultdomain.GetCaller(ctx), ChangeSet: vaultdomain.GetChangeSet(ctx), Time: now,
		RevertsChangeSet: vaultdomain.GetRevertedChangeSet(ctx),
	}, uid, r.limits.GetLimits().MergeWindow)
}
