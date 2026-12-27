// Package vaulttest gives the tests of the plugin a stub of the host over the notes they name, and the ports of the
// use cases over it. The files of a vault are in a folder of the test.
package vaulttest

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock/clocktest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/adapter/hostports"
)

// GetEpoch returns the moment that the clock of a test reports.
func GetEpoch() time.Time {
	return time.Date(2026, time.March, 2, 12, 0, 0, 0, time.UTC)
}

// NewClock creates a clock that reports GetEpoch until it is moved.
func NewClock() *clocktest.Fake {
	source := new(clocktest.Fake)
	source.Set(GetEpoch())
	return source
}

// Patience is how long a test gives something happening in the background before it calls the thing
// broken. It is a claim about the slowest machine the suite must pass on.
const Patience = 10 * time.Second

// Queries answers queries about a vault's notes, links and parse problems from
// the index.
type Queries struct {
	hostports.Notes
	hostports.Links
	hostports.Problems
}

func newQueries(on *Host) Queries {
	return Queries{
		Notes:    hostports.Notes{GetVault: NewVaults(on)},
		Links:    hostports.Links{GetVault: NewVaults(on)},
		Problems: hostports.Problems{GetVault: NewVaults(on)},
	}
}

// Stub is one vault of the stub host.
type Stub struct {
	Store *Store
	vault domain.Vault
	calls *calls
	files *files
	index *index
}

func newStub(vault domain.Vault, all error) *Stub {
	on := newCalls(all)
	return &Stub{
		Store: newStore(on), vault: vault, calls: on, files: newFiles(on, vault.Path), index: newIndex(on, vault.ID),
	}
}

func createStub(tb testing.TB, notes Notes) *Stub {
	tb.Helper()
	root := tb.TempDir()
	name := "vault-" + filepath.Base(filepath.Dir(root)) + "-" + filepath.Base(root)
	one := newStub(domain.Vault{ID: domain.VaultID(name), Name: name, Path: root, ManagedBy: ""}, nil)
	for path, content := range notes {
		one.SetNote(tb, path, content)
	}
	return one
}

// SetNote writes the text of the note to its file, as another program does, and gives the note to the index.
func (s *Stub) SetNote(tb testing.TB, path string, one Note) {
	tb.Helper()
	target := filepath.Join(s.vault.Path, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		tb.Fatal(err)
	}
	if err := os.WriteFile(target, []byte(one.Text), 0o600); err != nil {
		tb.Fatal(err)
	}
	s.index.setNote(path, one)
}

// DeleteNote deletes the file of the note and removes the note from the index.
func (s *Stub) DeleteNote(tb testing.TB, path string) {
	tb.Helper()
	if err := os.Remove(filepath.Join(s.vault.Path, filepath.FromSlash(path))); err != nil {
		tb.Fatal(err)
	}
	s.index.deleteNote(path)
}

// Fail makes every call of the name return the error. The name is the one of the method of the host.
func (s *Stub) Fail(call string, err error) { s.calls.fail(call, err) }

// FailWrite makes the writes of the file return the error.
func (s *Stub) FailWrite(path string, err error) {
	s.files.mu.Lock()
	defer s.files.mu.Unlock()
	s.files.writeErrs[path] = err
}

// SetIndexState sets the state that EnsureIndexed returns.
func (s *Stub) SetIndexState(state host.IndexState) {
	s.index.mu.Lock()
	defer s.index.mu.Unlock()
	s.index.state = state
}

// GetScanned returns the paths of every scan so far.
func (s *Stub) GetScanned() []string {
	s.files.mu.Lock()
	defer s.files.mu.Unlock()
	return slices.Clone(s.files.scanned)
}

// Env is one vault with the ports over it.
type Env struct {
	Host    *Host
	Stub    *Stub
	Vault   domain.Vault
	Ports   hostports.Ports
	Queries Queries
}

// New returns the ports over a host that shows a vault of the notes.
func New(tb testing.TB, notes Notes) Env {
	tb.Helper()
	one := createStub(tb, notes)
	on := newHost(one)
	on.vaults[one.vault.ID] = one
	return Env{
		Host: on, Stub: one, Vault: one.vault,
		Ports: hostports.New(NewVaults(on), NewFolders(on)), Queries: newQueries(on),
	}
}

// Installation is a host with several vaults that shows none of them, and the ports over it.
type Installation struct {
	Host    *Host
	Ports   hostports.Ports
	Queries Queries
}

// NewInstallation returns a host with no vault yet.
func NewInstallation() Installation {
	on := newHost(newStub(domain.Vault{ID: "", Name: "", Path: "", ManagedBy: ""}, host.ErrNoVault))
	return Installation{Host: on, Ports: hostports.New(NewVaults(on), NewFolders(on)), Queries: newQueries(on)}
}

func (i Installation) Add(tb testing.TB, notes Notes) domain.Vault {
	tb.Helper()
	one := createStub(tb, notes)
	i.Host.vaults[one.vault.ID] = one
	return one.vault
}

func (i Installation) GetVault(id domain.VaultID) *Stub { return i.Host.getStub(id) }
