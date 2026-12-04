// Package fetchfile downloads one absent file of a synced vault and places it in the vault.
package fetchfile

import (
	"context"
	"errors"
	"maps"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/fetchfile/fill"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/fetchfile/head"
)

var (
	// ErrBlobMissing means the server answered and holds no blob for the file.
	ErrBlobMissing = transfer.ErrBlobMissing
	// ErrNotAbsent means the vault does not list the file as absent.
	ErrNotAbsent = fill.ErrNotAbsent
	// ErrHeadChanged means the head of the file on the server is not the one the vault lists.
	ErrHeadChanged = head.ErrHeadChanged

	// ErrClosed means the downloads were stopped with their session and take no new call.
	ErrClosed = errors.New("the downloads were stopped")
)

// Deps are what the use case needs.
type Deps struct {
	Stage     fill.Stager
	Revisions ports.RevisionReader
	Format    note.RevisionFormat
	Opener    ports.BlobOpener
	Blobs     ports.BlobReader
	Crypto    ports.Crypto
	Host      ports.Host
	State     fill.State
	Shares    head.SharesReader
	Identity  ports.Identity
	Chain     ports.Chain
}

// FetchFile downloads the blob of an absent file in ranges, keeps what came in the store folder of the plugin
// so that a download resumes, and fills the file once its hash is the one of the entry. The bytes stay in the store
// folder when the vault refuses the file, and a pass keeps them while the file is listed as absent.
type FetchFile struct {
	fill     *fill.Fill
	mu       sync.Mutex
	running  map[string]*download
	isClosed bool
}

type download struct {
	done     chan struct{}
	err      error
	waiters  int
	cancel   context.CancelFunc
	vault    domain.VaultID
	path     string
	progress *fill.Progress
}

// GetProgress returns how far the running download of the file at path of the vault has come, and false when none runs.
func (u *FetchFile) GetProgress(vault domain.VaultID, path string) (ports.FetchProgress, bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	for _, own := range u.running {
		if own.vault == vault && own.path == path {
			total := own.progress.Total.Load()
			return ports.FetchProgress{Vault: own.vault, Bytes: min(own.progress.Bytes.Load(), total), Total: total, IsStaged: own.progress.IsStaged.Load()}, true
		}
	}
	return ports.FetchProgress{Vault: "", Bytes: 0, Total: 0, IsStaged: false}, false
}

// NewFetchFile returns the use case over the dependencies.
func NewFetchFile(deps Deps) *FetchFile {
	read := head.NewReadHead(head.Deps{Revisions: deps.Revisions, Format: deps.Format, Shares: deps.Shares, Identity: deps.Identity, Chain: deps.Chain})
	filled := fill.NewFill(fill.Deps{Stage: deps.Stage, Opener: deps.Opener, Blobs: deps.Blobs, Crypto: deps.Crypto, Host: deps.Host, State: deps.State, Head: read})
	return &FetchFile{fill: filled, mu: sync.Mutex{}, running: map[string]*download{}, isClosed: false}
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
		own = &download{done: make(chan struct{}), err: nil, waiters: 0, cancel: cancel, vault: id, path: path, progress: &fill.Progress{Bytes: atomic.Int64{}, Total: atomic.Int64{}, IsStaged: atomic.Bool{}}}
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
	own.err = u.fill.Execute(ctx, own.progress, id, path)
	u.mu.Lock()
	delete(u.running, key)
	u.mu.Unlock()
	own.cancel()
	close(own.done)
}

func (u *FetchFile) leave(own *download) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if own.waiters--; own.waiters == 0 {
		own.cancel()
	}
}
