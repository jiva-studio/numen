package testsupport

import (
	"context"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

// callErrors are the errors the calls of a stub return, by the name of the call, as in "Write", or by its name and
// the file, as in "Read books/atlas.epub".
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
	return &Space{Vault: NewVault(id), Feed: newFeed(), Folder: newFolder(), Texts: newTexts()}
}

// Spaces are the vaults of the host by id. The empty id names the vault the host shows. The ids the plugin asks for
// are recorded.
type Spaces struct {
	mu    sync.Mutex
	byID  map[domain.VaultID]*Space
	asked []domain.VaultID
}

// NewSpaces returns the vaults, the first of which is shown.
func NewSpaces(shown *Space, others ...*Space) *Spaces {
	byID := map[domain.VaultID]*Space{"": shown, shown.Vault.id: shown}
	for _, other := range others {
		byID[other.Vault.id] = other
	}
	return &Spaces{mu: sync.Mutex{}, byID: byID, asked: nil}
}

// Show makes the vault the one the host shows.
func (s *Spaces) Show(id domain.VaultID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.byID[""] = s.byID[id]
}

func (s *Spaces) Get(id domain.VaultID) *Space {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.asked = append(s.asked, id)
	return s.byID[id]
}

// TakeAskedIDs returns the ids the plugin asked for since the last call.
func (s *Spaces) TakeAskedIDs() []domain.VaultID {
	s.mu.Lock()
	defer s.mu.Unlock()
	asked := s.asked
	s.asked = nil
	return asked
}
