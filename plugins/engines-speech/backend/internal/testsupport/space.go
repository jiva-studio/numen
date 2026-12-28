// Package testsupport holds the stubs of the host the plugin reaches. Like every call to the host, a call of a stub
// with a canceled context returns the error of the context.
package testsupport

import (
	"context"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

// callErrors are the errors the calls of a stub return, by the name of the call, as in "Write", or by its name and
// the file, as in "Read lecture.wav".
type callErrors struct {
	mu     sync.Mutex
	byCall map[string]error
}

func newCallErrors() *callErrors {
	return &callErrors{mu: sync.Mutex{}, byCall: map[string]error{}}
}

// SetError makes the call return err until it is set to nil.
func (e *callErrors) SetError(call string, err error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.byCall[call] = err
}

func (e *callErrors) check(ctx context.Context, call, file string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return e.getError(call, file)
}

func (e *callErrors) getError(call, file string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if err := e.byCall[call]; err != nil {
		return err
	}
	return e.byCall[call+" "+file]
}

// Space is one vault of the host, with its file change feed and the folder and the texts the plugin has in it.
type Space struct {
	Vault  *Vault
	Feed   *Feed
	Folder *Folder
	Texts  *Texts
}

func NewSpace(id domain.VaultID) *Space {
	return &Space{Vault: newVault(id), Feed: newFeed(), Folder: newFolder(), Texts: newTexts()}
}

// Spaces are the vaults of the host by id. The empty id names the vault the host shows.
type Spaces struct {
	byID map[domain.VaultID]*Space
}

// NewSpaces returns the vaults, the first of which is shown.
func NewSpaces(shown *Space, others ...*Space) Spaces {
	byID := map[domain.VaultID]*Space{"": shown, shown.Vault.id: shown}
	for _, other := range others {
		byID[other.Vault.id] = other
	}
	return Spaces{byID: byID}
}

func (s Spaces) Get(id domain.VaultID) *Space { return s.byID[id] }

func (s Spaces) ReadFile(ctx context.Context, vault domain.VaultID, path string) ([]byte, error) {
	content, _, err := s.Get(vault).Vault.Read(ctx, path)
	return content, err
}

func (s Spaces) GetActiveVaultID(ctx context.Context) (domain.VaultID, error) {
	shown, err := s.Get("").Vault.GetVault(ctx)
	return shown.ID, err
}

// Reader reads the files, the name and the file change feed of a vault.
type Reader struct {
	*Vault
	feed *Feed
}

func (s *Space) NewReader() Reader { return Reader{Vault: s.Vault, feed: s.Feed} }

func (r Reader) ListFileChanges(ctx context.Context, q host.FileChangeQuery) (host.FileChangePage, error) {
	return r.feed.ListFileChanges(ctx, q)
}
