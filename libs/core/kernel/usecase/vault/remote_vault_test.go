package vault_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/appstate"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultfolder"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
	vaults "github.com/jiva-studio/numen/libs/core/kernel/usecase/vault"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

type connection struct {
	remoteID string
	vaultID  domain.VaultID
}

type fakeProvider struct {
	listed       []vaultdomain.RemoteVault
	listFailure  error
	connectError error
	onConnect    func()
	connected    []connection

	disconnectError error
	disconnected    []domain.VaultID
}

func (p *fakeProvider) ListRemoteVaults(context.Context) ([]vaultdomain.RemoteVault, error) {
	return p.listed, p.listFailure
}

func (p *fakeProvider) ConnectRemoteVault(_ context.Context, remoteID string, vaultID domain.VaultID) error {
	p.connected = append(p.connected, connection{remoteID: remoteID, vaultID: vaultID})
	if p.onConnect != nil {
		p.onConnect()
	}
	return p.connectError
}

func (p *fakeProvider) DisconnectRemoteVault(_ context.Context, vaultID domain.VaultID) error {
	p.disconnected = append(p.disconnected, vaultID)
	return p.disconnectError
}

type fixedFolders struct{ home, documents string }

func (f fixedFolders) GetHomeFolder() (string, error) { return f.home, nil }

func (f fixedFolders) GetDocumentsFolder() (string, error) { return f.documents, nil }

type remoteFixture struct {
	t        *testing.T
	registry *appstate.VaultRegistry
	provider *fakeProvider
	parent   string
	open     *vaults.OpenRemoteVault
}

func newRemoteFixture(t *testing.T) *remoteFixture {
	t.Helper()
	registry := registryAt(t)
	clock := testsupport.GetMachine()
	parent := t.TempDir()
	user := fixedFolders{home: filepath.Join(parent, "home"), documents: filepath.Join(parent, "Documents")}
	add := vaults.NewAdd(vaultreader.Identity{}, registry, registry, registry, clock, user)
	provider := &fakeProvider{}
	open := vaults.NewOpenRemoteVault(registry, registry, vaults.RemoteVaultPlaces{Paths: vaultfolder.Folders{}, Folders: vaultfolder.Folders{}, User: user}, add, provider, clock)
	return &remoteFixture{t: t, registry: registry, provider: provider, parent: parent, open: open}
}

func (f *remoteFixture) listVaults() []domain.Vault {
	f.t.Helper()
	listed, err := f.registry.List()
	if err != nil {
		f.t.Fatal(err)
	}
	return listed
}

func (f *remoteFixture) makeFolder(name string, files ...string) string {
	f.t.Helper()
	path := filepath.Join(f.parent, name)
	if err := os.MkdirAll(path, 0o755); err != nil {
		f.t.Fatal(err)
	}
	for _, file := range files {
		if err := os.WriteFile(filepath.Join(path, file), []byte("x"), 0o600); err != nil {
			f.t.Fatal(err)
		}
	}
	return path
}

func TestARemoteVaultIsOpenedInANewFolderThatIsRegisteredAndConnected(t *testing.T) {
	f := newRemoteFixture(t)
	path := filepath.Join(f.parent, "Notes")

	id, err := f.open.Execute(t.Context(), "r-1", path)

	if err != nil {
		t.Fatal(err)
	}
	listed := f.listVaults()
	if len(listed) != 1 || listed[0].ID != id || filepath.Base(listed[0].Path) != "Notes" || listed[0].Name != "Notes" {
		t.Errorf("the list holds %+v, want the vault %s named Notes", listed, id)
	}
	if len(f.provider.connected) != 1 || f.provider.connected[0] != (connection{remoteID: "r-1", vaultID: id}) {
		t.Errorf("the provider connected %+v, want r-1 to %s", f.provider.connected, id)
	}
	if info, err := os.Stat(path); err != nil || !info.IsDir() {
		t.Errorf("the folder of the vault is not there: %v", err)
	}
}

func TestARemoteVaultIsOpenedInAnEmptyFolderThatExists(t *testing.T) {
	f := newRemoteFixture(t)
	path := f.makeFolder("Empty")

	id, err := f.open.Execute(t.Context(), "r-1", path)

	if err != nil {
		t.Fatal(err)
	}
	if listed := f.listVaults(); len(listed) != 1 || listed[0].ID != id {
		t.Errorf("the list holds %+v", listed)
	}
}

func TestAPathThatCannotBeAVaultFolderIsRefusedBeforeAnythingIsMade(t *testing.T) {
	f := newRemoteFixture(t)
	existing := f.makeFolder("Existing")
	if _, err := f.open.Execute(t.Context(), "r-0", existing); err != nil {
		t.Fatal(err)
	}
	f.provider.connected = nil
	filled := f.makeFolder("Filled", "a.md")
	file := f.makeFolder("Holder", "file.md")
	home := filepath.Join(f.parent, "home")
	if err := os.Mkdir(home, 0o755); err != nil {
		t.Fatal(err)
	}
	root := filepath.VolumeName(f.parent) + string(os.PathSeparator)
	cases := map[string]string{
		"empty":                    "",
		"relative":                 "Notes",
		"a whole disk":             root,
		"the home folder":          home,
		"no parent":                filepath.Join(f.parent, "missing", "Notes"),
		"inside a vault":           filepath.Join(existing, "Notes"),
		"a folder holding a vault": f.parent,
		"a filled folder":          filled,
		"a file":                   filepath.Join(file, "file.md"),
	}

	for name, path := range cases {
		_, err := f.open.Execute(t.Context(), "r-1", path)

		if err == nil {
			t.Errorf("%s: the vault was opened at %q", name, path)
		}
		if len(f.provider.connected) != 0 {
			t.Errorf("%s: the provider was asked to connect %+v", name, f.provider.connected)
		}
	}
	if listed := f.listVaults(); len(listed) != 1 {
		t.Errorf("the list holds %d vaults after the refusals, want the one added before", len(listed))
	}
	if _, err := os.Stat(filepath.Join(f.parent, "missing")); !os.IsNotExist(err) {
		t.Errorf("a folder was made for a path that has no parent: %v", err)
	}
	if _, err := os.Stat(filepath.Join(filled, "a.md")); err != nil {
		t.Errorf("the file of the filled folder is gone: %v", err)
	}
}

func TestAPathThatIsNotValidIsAnInvalidPathError(t *testing.T) {
	f := newRemoteFixture(t)

	_, err := f.open.Execute(t.Context(), "r-1", "Notes")

	if !errors.Is(err, vaultdomain.ErrInvalidPath) {
		t.Errorf("the error is %v, want ErrInvalidPath", err)
	}
	_, err = f.open.Execute(t.Context(), "r-1", f.makeFolder("Filled", "a.md"))
	if !errors.Is(err, vaultdomain.ErrInvalidPath) {
		t.Errorf("the error for a filled folder is %v, want ErrInvalidPath", err)
	}
}

func TestOpenRemoteVault_ConnectFails_RemovesTheVaultAndTheCreatedFolder(t *testing.T) {
	f := newRemoteFixture(t)
	path := filepath.Join(f.parent, "Notes")
	failure := errors.New("the server is down")
	f.provider.connectError = failure
	f.provider.onConnect = func() {
		if err := os.WriteFile(filepath.Join(path, "from-provider.md"), []byte("x"), 0o600); err != nil {
			t.Error(err)
		}
	}

	_, err := f.open.Execute(t.Context(), "r-1", path)

	if !errors.Is(err, failure) {
		t.Fatalf("the error is %v, want the one of the provider", err)
	}
	if listed := f.listVaults(); len(listed) != 0 {
		t.Errorf("the list holds %+v after the failure", listed)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("the folder the call made is still there: %v", err)
	}
}

func TestAFailedConnectionKeepsAFolderThatExistedBeforeAndEmptiesIt(t *testing.T) {
	f := newRemoteFixture(t)
	path := f.makeFolder("Existing")
	f.provider.connectError = errors.New("the server is down")

	_, err := f.open.Execute(t.Context(), "r-1", path)

	if err == nil {
		t.Fatal("the connection did not fail")
	}
	entries, readErr := os.ReadDir(path)
	if readErr != nil {
		t.Fatalf("the folder that existed before is gone: %v", readErr)
	}
	if len(entries) != 0 {
		t.Errorf("%d entries of the call are left in the folder", len(entries))
	}
	if listed := f.listVaults(); len(listed) != 0 {
		t.Errorf("the list holds %+v after the failure", listed)
	}
}

func TestAFailedConnectionKeepsAFileThatIsOlderThanTheCall(t *testing.T) {
	f := newRemoteFixture(t)
	path := filepath.Join(f.parent, "Notes")
	f.provider.connectError = errors.New("the server is down")
	f.provider.onConnect = func() {
		kept := filepath.Join(path, "mine.md")
		if err := os.WriteFile(kept, []byte("x"), 0o600); err != nil {
			t.Error(err)
		}
		old := testsupport.GetMachine().Now().Add(-time.Hour)
		if err := os.Chtimes(kept, old, old); err != nil {
			t.Error(err)
		}
	}

	_, err := f.open.Execute(t.Context(), "r-1", path)

	if err == nil {
		t.Fatal("the connection did not fail")
	}
	if _, statErr := os.Stat(filepath.Join(path, "mine.md")); statErr != nil {
		t.Errorf("the file of the person was removed: %v", statErr)
	}
	if listed := f.listVaults(); len(listed) != 0 {
		t.Errorf("the list holds %+v after the failure", listed)
	}
}

func TestRemoteVaultsAreListedFromTheProvider(t *testing.T) {
	provider := &fakeProvider{listed: []vaultdomain.RemoteVault{{RemoteID: "r-1", Name: "Notes", SizeBytes: 5, VaultID: "v-1"}}}

	got, err := vaults.NewListRemoteVaults(provider).Execute(t.Context())

	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].RemoteID != "r-1" || got[0].VaultID != "v-1" || got[0].SizeBytes != 5 {
		t.Errorf("the list is %+v", got)
	}
}

func TestListRemoteVaults_ProviderIsOffOrOffersNothing_ReturnsEmptyList(t *testing.T) {
	cases := map[string]*fakeProvider{
		"missing":     {listFailure: &plugindomain.UnavailableError{Reason: plugindomain.NotInstalled}},
		"disabled":    {listFailure: &plugindomain.UnavailableError{Reason: plugindomain.Disabled}},
		"no identity": {listFailure: &plugindomain.UnavailableError{Reason: plugindomain.RequirementUnmet}},
		"nothing":     {},
	}

	for name, provider := range cases {
		got, err := vaults.NewListRemoteVaults(provider).Execute(t.Context())

		if err != nil || got == nil || len(got) != 0 {
			t.Errorf("%s: the list is %#v and the error %v, want an empty list and no error", name, got, err)
		}
	}
}

func TestListRemoteVaults_ProviderFailureDoesNotReturnPartialResults(t *testing.T) {
	failure := &plugindomain.UnavailableError{Reason: plugindomain.Failed}
	provider := &fakeProvider{listFailure: failure, listed: []vaultdomain.RemoteVault{{RemoteID: "r-1"}}}
	got, err := vaults.NewListRemoteVaults(provider).Execute(t.Context())
	if !errors.Is(err, failure) || len(got) != 0 {
		t.Errorf("the list is %#v and the error %v, want no vaults and the provider failure", got, err)
	}
}

func TestListRemoteVaults_ProviderRefuses_ReturnsTheReason(t *testing.T) {
	provider := &fakeProvider{listFailure: fmt.Errorf("list: %w", vaultdomain.RemoteListRefusedError{Reason: "error.deviceRemoved"})}

	got, err := vaults.NewListRemoteVaults(provider).Execute(t.Context())

	if refused, ok := errors.AsType[vaultdomain.RemoteListRefusedError](err); !ok || refused.Reason != "error.deviceRemoved" {
		t.Errorf("the error is %v, want the reason of the provider", err)
	}
	if got == nil || len(got) != 0 {
		t.Errorf("the list is %#v, want an empty one", got)
	}
}

// brokenFolders is the filesystem of this machine with the questions it asks recorded, and with an operation
// failing when a test names it: "state <path>", "create", "remove created" or "remove empty".
type brokenFolders struct {
	vaultfolder.Folders
	fails map[string]error
	asked *[]string
}

func (f brokenFolders) GetFolderState(path string) (vaultdomain.FolderState, error) {
	*f.asked = append(*f.asked, "state "+path)
	if err := f.fails["state "+path]; err != nil {
		return vaultdomain.FolderState{}, err
	}
	return f.Folders.GetFolderState(path)
}

func (f brokenFolders) CreateFolder(path string) error {
	if err := f.fails["create"]; err != nil {
		return err
	}
	return f.Folders.CreateFolder(path)
}

func (f brokenFolders) RemoveCreated(path string, since time.Time) error {
	if err := f.fails["remove created"]; err != nil {
		return err
	}
	return f.Folders.RemoveCreated(path, since)
}

func (f brokenFolders) RemoveEmptyFolder(path string) error {
	if err := f.fails["remove empty"]; err != nil {
		return err
	}
	return f.Folders.RemoveEmptyFolder(path)
}

type failingRemover struct{ err error }

func (r failingRemover) Remove(domain.VaultID) error { return r.err }

type brokenUser struct {
	fixedFolders
	home, documents error
}

func (u brokenUser) GetHomeFolder() (string, error) {
	if u.home != nil {
		return "", u.home
	}
	return u.fixedFolders.GetHomeFolder()
}

func (u brokenUser) GetDocumentsFolder() (string, error) {
	if u.documents != nil {
		return "", u.documents
	}
	return u.fixedFolders.GetDocumentsFolder()
}

type brokenRemoteScene struct {
	registry *appstate.VaultRegistry
	provider *fakeProvider
	folders  brokenFolders
	user     brokenUser
	list     failingRegistry
	remover  vaultport.VaultRemover
	parent   string
}

func newBrokenRemoteScene(t *testing.T) *brokenRemoteScene {
	t.Helper()
	registry := registryAt(t)
	parent := t.TempDir()
	return &brokenRemoteScene{
		registry: registry,
		provider: &fakeProvider{},
		folders:  brokenFolders{fails: map[string]error{}, asked: &[]string{}},
		user:     brokenUser{fixedFolders: fixedFolders{home: filepath.Join(parent, "home"), documents: filepath.Join(parent, "Documents")}},
		list:     failingRegistry{VaultRegistry: registry},
		remover:  registry,
		parent:   parent,
	}
}

func (s *brokenRemoteScene) open(t *testing.T, path string) error {
	t.Helper()
	clock := testsupport.GetMachine()
	add := vaults.NewAdd(vaultreader.Identity{}, s.registry, s.registry, s.registry, clock, s.user)
	places := vaults.RemoteVaultPlaces{Paths: vaultfolder.Folders{}, Folders: s.folders, User: s.user}
	_, err := vaults.NewOpenRemoteVault(s.list, s.remover, places, add, s.provider, clock).Execute(t.Context(), "r-1", path)
	return err
}

func (s *brokenRemoteScene) countVaults(t *testing.T) int {
	t.Helper()
	listed, err := s.registry.List()
	if err != nil {
		t.Fatal(err)
	}
	return len(listed)
}

func TestARemoteVaultPathWithATrailingSeparatorIsTheFolderItself(t *testing.T) {
	s := newBrokenRemoteScene(t)
	path := filepath.Join(s.parent, "Notes")

	if err := s.open(t, path+string(os.PathSeparator)); err != nil {
		t.Fatal(err)
	}
	listed, err := s.registry.List()
	if err != nil || len(listed) != 1 || listed[0].Name != "Notes" {
		t.Errorf("the list holds %+v (%v), want the vault Notes", listed, err)
	}
}

func TestARemoteVaultIsNotOpenedWhenTheMachineFails(t *testing.T) {
	cases := map[string]func(s *brokenRemoteScene) string{
		"the home folder": func(s *brokenRemoteScene) string {
			s.user.home = errFailed
			return filepath.Join(s.parent, "Notes")
		},
		"the parent folder": func(s *brokenRemoteScene) string {
			s.folders.fails["state "+s.parent] = errFailed
			return filepath.Join(s.parent, "Notes")
		},
		"the folder": func(s *brokenRemoteScene) string {
			path := filepath.Join(s.parent, "Notes")
			s.folders.fails["state "+path] = errFailed
			return path
		},
		"the list": func(s *brokenRemoteScene) string {
			s.list.list = errFailed
			return filepath.Join(s.parent, "Notes")
		},
		"the new folder": func(s *brokenRemoteScene) string {
			s.folders.fails["create"] = errFailed
			return filepath.Join(s.parent, "Notes")
		},
	}

	for name, arrange := range cases {
		s := newBrokenRemoteScene(t)
		path := arrange(s)

		err := s.open(t, path)

		if !errors.Is(err, errFailed) {
			t.Errorf("%s: the error is %v, want the one of the machine", name, err)
		}
		if len(s.provider.connected) != 0 || s.countVaults(t) != 0 {
			t.Errorf("%s: the provider connected %+v and the list holds %d vaults", name, s.provider.connected, s.countVaults(t))
		}
		if _, statErr := os.Stat(path); !os.IsNotExist(statErr) {
			t.Errorf("%s: a folder is at %s: %v", name, path, statErr)
		}
	}
}

func TestAFailedConnectionReportsEveryStepOfTheUndoThatFails(t *testing.T) {
	cases := map[string]func(s *brokenRemoteScene){
		"the list":                 func(s *brokenRemoteScene) { s.remover = failingRemover{err: errFailed} },
		"what the call made":       func(s *brokenRemoteScene) { s.folders.fails["remove created"] = errFailed },
		"the folder the call made": func(s *brokenRemoteScene) { s.folders.fails["remove empty"] = errFailed },
	}
	down := errors.New("the server is down")

	for name, arrange := range cases {
		s := newBrokenRemoteScene(t)
		s.provider.connectError = down
		arrange(s)

		err := s.open(t, filepath.Join(s.parent, "Notes"))

		if !errors.Is(err, down) || !errors.Is(err, errFailed) {
			t.Errorf("%s: the error is %v, want the failed connection and the failed undo", name, err)
		}
	}
}

func TestAPlaceUnfitForARemoteVaultIsRejectedWithItsReason(t *testing.T) {
	s := newBrokenRemoteScene(t)
	holder := filepath.Join(s.parent, "Holder")
	if err := os.WriteFile(holder, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(s.parent, "file.md")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	cases := map[string]struct{ path, reason string }{
		"a whole disk":       {path: filepath.VolumeName(s.parent) + string(os.PathSeparator), reason: "whole disk"},
		"the home folder":    {path: filepath.Join(s.parent, "home"), reason: "home folder"},
		"no parent":          {path: filepath.Join(s.parent, "missing", "Notes"), reason: "not a folder that exists"},
		"a file as a parent": {path: filepath.Join(holder, "Notes"), reason: "not a folder that exists"},
		"a file":             {path: file, reason: "is a file"},
	}

	for name, c := range cases {
		err := s.open(t, c.path)

		if !errors.Is(err, vaultdomain.ErrInvalidPath) || !strings.Contains(err.Error(), c.reason) {
			t.Errorf("%s: the error is %v, want an invalid path that is %s", name, err, c.reason)
		}
	}
	if _, err := os.Stat(filepath.Join(s.parent, "home")); !os.IsNotExist(err) {
		t.Errorf("a folder was made for the home folder: %v", err)
	}
}

func TestADiskOrTheHomeFolderIsRejectedBeforeTheFilesystemIsAsked(t *testing.T) {
	cases := map[string]func(s *brokenRemoteScene) string{
		"a whole disk":    func(s *brokenRemoteScene) string { return filepath.VolumeName(s.parent) + string(os.PathSeparator) },
		"the home folder": func(s *brokenRemoteScene) string { return filepath.Join(s.parent, "home") },
		"a home folder that cannot be read": func(s *brokenRemoteScene) string {
			s.user.home = errFailed
			return filepath.Join(s.parent, "Notes")
		},
	}

	for name, place := range cases {
		s := newBrokenRemoteScene(t)

		if err := s.open(t, place(s)); err == nil {
			t.Fatalf("%s: the vault was opened", name)
		}
		if len(*s.folders.asked) != 0 {
			t.Errorf("%s: the filesystem was asked %v", name, *s.folders.asked)
		}
	}
}

func TestARemoteVaultInsideAVaultIsRejectedBeforeItsFolderIsMade(t *testing.T) {
	s := newBrokenRemoteScene(t)
	parent, err := filepath.EvalSymlinks(s.parent)
	if err != nil {
		t.Fatal(err)
	}
	existing := filepath.Join(parent, "Existing")
	if err := s.open(t, existing); err != nil {
		t.Fatal(err)
	}
	s.folders.fails["create"] = errFailed

	err = s.open(t, filepath.Join(existing, "Notes"))

	var overlap *domain.OverlapError
	if !errors.As(err, &overlap) || !overlap.IsInside || overlap.Vault.Path != existing {
		t.Errorf("the error is %v, want the vault at %s around the path", err, existing)
	}
}
