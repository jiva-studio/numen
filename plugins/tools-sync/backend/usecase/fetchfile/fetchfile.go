// Package fetchfile downloads one absent file of a synced vault and places it in the vault.
package fetchfile

import (
	"context"
	"errors"
	"maps"
	"slices"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

var (
	// ErrBlobMissing means the server answered and holds no blob for the file.
	ErrBlobMissing = transfer.ErrBlobMissing
	// ErrNotAbsent means the vault does not list the file as absent.
	ErrNotAbsent = transfer.ErrNotAbsent
	// ErrNoRecord means the vault lists the file as absent and the sync has no record of it.
	ErrNoRecord = transfer.ErrNoRecord
	// ErrHeadChanged means the head of the file on the server is not the one the vault lists.
	ErrHeadChanged = transfer.ErrHeadChanged

	// ErrClosed means the downloads were stopped with their session and take no new call.
	ErrClosed = errors.New("the downloads were stopped")
)

// Filler downloads the blob of an absent file and fills the file with it, counting what came in count.
type Filler interface {
	Execute(ctx context.Context, count ports.FetchCount, id domain.VaultID, path string) error
}

// Deps are what the use case needs.
type Deps struct {
	Fill Filler
}

// FetchFile downloads the blob of an absent file in ranges, keeps what came in the store folder of the plugin
// so that a download resumes, and fills the file once its hash is the one of the entry. The bytes stay in the store
// folder when the vault refuses the file, and a pass keeps them while the file is listed as absent.
type FetchFile struct {
	fill     Filler
	slots    chan struct{}
	mu       sync.Mutex
	running  map[string]*download
	isClosed bool
}

// fillsAtOnce is how many files come down at once. A file of up to 64 MiB is held whole in memory while it is opened,
// so the taps on many absent files wait for their turn instead of filling the memory.
const fillsAtOnce = 4

type download struct {
	done     chan struct{}
	err      error
	waiters  int
	cancel   context.CancelFunc
	vault    domain.VaultID
	path     string
	progress *fetchCount
}

// GetProgress returns how far the running download of the file at path of the vault has come, and false when none runs.
func (u *FetchFile) GetProgress(vault domain.VaultID, path string) (ports.FetchProgress, bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	for _, own := range u.running {
		if own.vault == vault && own.path == path {
			bytes, total, isStaged := own.progress.Read()
			return ports.FetchProgress{Vault: own.vault, Bytes: bytes, Total: total, IsStaged: isStaged}, true
		}
	}
	return ports.FetchProgress{Vault: "", Bytes: 0, Total: 0, IsStaged: false}, false
}

// NewFetchFile returns the use case over the dependencies.
func NewFetchFile(deps Deps) *FetchFile {
	return &FetchFile{fill: deps.Fill, slots: make(chan struct{}, fillsAtOnce), mu: sync.Mutex{}, running: map[string]*download{}, isClosed: false}
}

// Execute downloads the file at path. Two calls for one path share one download, and each returns its result. The
// download does not end when the call that began it ends; it ends when no call is left waiting for it, and a call
// that comes then waits for that end and starts a download of its own.
func (u *FetchFile) Execute(ctx context.Context, id domain.VaultID, path string) error {
	key := string(id) + "\x00" + path
	for {
		own, isJoined, err := u.join(ctx, key, id, path)
		if err != nil {
			return err
		}
		if !isJoined {
			select {
			case <-own.done:
				continue
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		select {
		case <-own.done:
			return own.err
		case <-ctx.Done():
			u.leave(own)
			return ctx.Err()
		}
	}
}

func (u *FetchFile) join(ctx context.Context, key string, id domain.VaultID, path string) (*download, bool, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.isClosed {
		return nil, false, ErrClosed
	}
	own, isRunning := u.running[key]
	if isRunning && own.waiters == 0 {
		return own, false, nil
	}
	if !isRunning {
		runCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
		own = &download{done: make(chan struct{}), err: nil, waiters: 0, cancel: cancel, vault: id, path: path, progress: newFetchCount()}
		u.running[key] = own
		go u.finish(runCtx, key, own, id, path)
	}
	own.waiters++
	return own, true, nil
}

// Close stops the running downloads, waits until each has ended, and refuses every later call. The bytes that came
// stay in the store folder, so a download of the next session goes on from them. Two sessions never write one part.
func (u *FetchFile) Close() {
	u.mu.Lock()
	u.isClosed = true
	running := slices.Collect(maps.Values(u.running))
	u.mu.Unlock()
	for _, own := range running {
		own.cancel()
	}
	for _, own := range running {
		<-own.done
	}
}

func (u *FetchFile) finish(ctx context.Context, key string, own *download, id domain.VaultID, path string) {
	own.err = u.fillInTurn(ctx, own, id, path)
	u.mu.Lock()
	delete(u.running, key)
	u.mu.Unlock()
	own.cancel()
	close(own.done)
}

func (u *FetchFile) fillInTurn(ctx context.Context, own *download, id domain.VaultID, path string) error {
	select {
	case u.slots <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-u.slots }()
	return u.fill.Execute(ctx, own.progress, id, path)
}

func (u *FetchFile) leave(own *download) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if own.waiters--; own.waiters == 0 {
		own.cancel()
	}
}
