package scan

import (
	"context"
	"crypto/sha256"
	"errors"
	"slices"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/todos/backend/index"
	"github.com/jiva-studio/numen/plugins/todos/backend/ports"
	"github.com/jiva-studio/numen/plugins/todos/backend/todo"
)

// maxReads is how many notes are read at once.
const maxReads = 8

// checkFunc brings the entry of one note up to date and reports whether its task list changed.
type checkFunc func(ctx context.Context, path string) (bool, error)

// noteReader brings the entry of one note up to date with the note.
type noteReader struct {
	files ports.FileReader
	parse ParseFunc
	store *index.Index
}

func visit(ctx context.Context, paths []string, check checkFunc) (bool, error) {
	var (
		group     sync.WaitGroup
		mu        sync.Mutex
		isChanged bool
		failure   error
	)
	slots := make(chan struct{}, maxReads)
loop:
	for _, path := range paths {
		select {
		case slots <- struct{}{}:
		case <-ctx.Done():
			break loop
		}
		group.Go(func() {
			defer func() { <-slots }()
			changed, err := check(ctx, path)
			mu.Lock()
			defer mu.Unlock()
			isChanged = isChanged || changed
			if failure == nil {
				failure = err
			}
		})
	}
	group.Wait()
	if failure == nil {
		failure = ctx.Err()
	}
	return isChanged, failure
}

func (r *noteReader) checkNote(ctx context.Context, path string) (bool, error) {
	stat, err := r.files.StatFile(ctx, path)
	if err != nil {
		return r.recordFailure(ctx, path, err)
	}
	if stat.Kind != domain.KindNote {
		return r.drop(path), nil
	}
	known, isKnown := r.store.Get(path)
	if isKnown && known.Stat.IsUnchanged(stat) && known.Stat.FileID == stat.FileID {
		return false, nil
	}
	return r.readNote(ctx, path)
}

func (r *noteReader) readNote(ctx context.Context, path string) (bool, error) {
	raw, stat, err := r.files.Read(ctx, path)
	if err != nil {
		return r.recordFailure(ctx, path, err)
	}
	return r.storeNote(path, raw, stat), nil
}

func (r *noteReader) storeNote(path string, raw []byte, stat domain.FileStat) bool {
	hash := sha256.Sum256(raw)
	known, isKnown := r.store.Get(path)
	if isKnown && known.Hash == hash {
		known.Stat = stat
		r.store.Put(path, known)
		return false
	}
	next := index.Entry{Stat: stat, Hash: hash, Tasks: nil, Tags: known.Tags, IsUnreadable: false}
	tasks, err := r.parse(raw)
	if err != nil {
		next.IsUnreadable = true
	}
	for n := range tasks {
		tasks[n].Path = path
	}
	next.Tasks = tasks
	r.store.Put(path, next)
	return !isSame(known, next)
}

func (r *noteReader) recordFailure(ctx context.Context, path string, err error) (bool, error) {
	if ctx.Err() != nil || errors.Is(err, host.ErrNoVault) || errors.Is(err, host.ErrUnknownVault) {
		return false, err
	}
	if errors.Is(err, host.ErrNotExist) || errors.Is(err, host.ErrNotANote) {
		return r.drop(path), nil
	}
	unreadable := index.Entry{Stat: domain.FileStat{}, Hash: [sha256.Size]byte{}, Tasks: nil, Tags: nil, IsUnreadable: true}
	known := r.store.Put(path, unreadable)
	return !isSame(known, unreadable), nil
}

func (r *noteReader) drop(path string) bool {
	known, isKnown := r.store.Drop(path)
	return isKnown && !isSame(known, newEmptyEntry())
}

func isSame(a, b index.Entry) bool {
	if a.IsUnreadable != b.IsUnreadable || len(a.Tasks) != len(b.Tasks) {
		return false
	}
	return len(a.Tasks) == 0 || slices.EqualFunc(a.Tasks, b.Tasks, todo.Task.IsSame)
}

func newEmptyEntry() index.Entry {
	return index.Entry{Stat: domain.FileStat{}, Hash: [sha256.Size]byte{}, Tasks: nil, Tags: nil, IsUnreadable: false}
}
