package pull

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/healthkey"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/unsaved"
)

const (
	// KeyUnsaved is the prefix of the health item of files the host could not write.
	KeyUnsaved = unsaved.Key

	firstRetry = time.Minute
	lastRetry  = 30 * time.Minute
	// lastShift is the first doubling of firstRetry that reaches lastRetry; a longer shift can overflow.
	lastShift = 5
)

// fileError is a refusal of the host to write one file. It stops that file only.
type fileError struct {
	path  string
	cause error
}

func (e *fileError) Error() string { return fmt.Sprintf("write %s: %v", e.path, e.cause) }

func (e *fileError) Unwrap() error { return e.cause }

func getRefusal(ctx context.Context, err error) (*fileError, bool) {
	var refusal *fileError
	return refusal, errors.As(err, &refusal) && ctx.Err() == nil
}

type retryKey struct {
	vault domain.VaultID
	file  string
}

type retry struct {
	rev      string
	failures int
	until    time.Time
}

// Retries is when each file the host refused is tried again: a minute after the first refusal, then twice as long
// after each, up to half an hour. A new revision of the file is tried at once. They are kept while the plugin runs.
type Retries struct {
	mu   sync.Mutex
	held map[retryKey]retry
}

// NewRetries returns the waits of no file.
func NewRetries() *Retries { return &Retries{mu: sync.Mutex{}, held: map[retryKey]retry{}} }

func (r *Retries) isWaiting(key retryKey, rev string, now time.Time) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	one, isHeld := r.held[key]
	return isHeld && one.rev == rev && now.Before(one.until)
}

func (r *Retries) fail(key retryKey, rev string, now time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	one := r.held[key]
	if one.rev != rev {
		one = retry{rev: rev, failures: 0, until: time.Time{}}
	}
	one.failures++
	one.until = now.Add(min(firstRetry<<min(one.failures-1, lastShift), lastRetry))
	r.held[key] = one
}

func (r *Retries) forget(key retryKey) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.held, key)
}

func (r *run) getRetryKey(stored *note.StoredRevision) retryKey {
	return retryKey{vault: r.in.VaultID, file: string(stored.Revision.FileID)}
}

func (r *run) skipFile(stored *note.StoredRevision, refusal *fileError) {
	r.retries.fail(r.getRetryKey(stored), string(stored.ID), r.deps.Clock.Now())
	r.keepUnsaved(stored, refusal.path)
}

func (r *run) keepUnsaved(stored *note.StoredRevision, path string) {
	r.hold(stored.Seq)
	if !slices.Contains(r.unsaved, path) {
		r.unsaved = append(r.unsaved, path)
	}
}

func (r *run) isWaiting(stored *note.StoredRevision) bool {
	return r.retries.isWaiting(r.getRetryKey(stored), string(stored.ID), r.deps.Clock.Now())
}

func (r *run) reportUnsaved(ctx context.Context) error {
	key := healthkey.Create(KeyUnsaved, string(r.in.VaultID))
	if len(r.unsaved) == 0 {
		return r.deps.Health.Clear(ctx, key)
	}
	return r.deps.Health.Report(ctx, health.Item{
		Key: key, Severity: health.Warning, Text: unsaved.GetText(len(r.unsaved)), Detail: unsaved.GetDetail(r.unsaved, health.MaxDetailLength), Action: nil,
	})
}

func refuseNotANote(path string, err error) error {
	if errors.Is(err, host.ErrNotANote) {
		return &fileError{path: path, cause: err}
	}
	return err
}
