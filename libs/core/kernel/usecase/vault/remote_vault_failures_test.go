package vault_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/appstate"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultfolder"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
	vaults "github.com/jiva-studio/numen/libs/core/kernel/usecase/vault"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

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

type refusingRemover struct{ err error }

func (r refusingRemover) Remove(domain.VaultID) error { return r.err }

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
	list     refusingRegistry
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
		list:     refusingRegistry{VaultRegistry: registry},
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
			s.user.home = errRefused
			return filepath.Join(s.parent, "Notes")
		},
		"the parent folder": func(s *brokenRemoteScene) string {
			s.folders.fails["state "+s.parent] = errRefused
			return filepath.Join(s.parent, "Notes")
		},
		"the folder": func(s *brokenRemoteScene) string {
			path := filepath.Join(s.parent, "Notes")
			s.folders.fails["state "+path] = errRefused
			return path
		},
		"the list": func(s *brokenRemoteScene) string {
			s.list.list = errRefused
			return filepath.Join(s.parent, "Notes")
		},
		"the new folder": func(s *brokenRemoteScene) string {
			s.folders.fails["create"] = errRefused
			return filepath.Join(s.parent, "Notes")
		},
	}

	for name, arrange := range cases {
		s := newBrokenRemoteScene(t)
		path := arrange(s)

		err := s.open(t, path)

		if !errors.Is(err, errRefused) {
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
		"the list":                 func(s *brokenRemoteScene) { s.remover = refusingRemover{err: errRefused} },
		"what the call made":       func(s *brokenRemoteScene) { s.folders.fails["remove created"] = errRefused },
		"the folder the call made": func(s *brokenRemoteScene) { s.folders.fails["remove empty"] = errRefused },
	}
	down := errors.New("the server is down")

	for name, arrange := range cases {
		s := newBrokenRemoteScene(t)
		s.provider.connectError = down
		arrange(s)

		err := s.open(t, filepath.Join(s.parent, "Notes"))

		if !errors.Is(err, down) || !errors.Is(err, errRefused) {
			t.Errorf("%s: the error is %v, want the failed connection and the failed undo", name, err)
		}
	}
}

func TestAPlaceThatCannotHoldARemoteVaultIsRefusedWithItsReason(t *testing.T) {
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

func TestADiskOrTheHomeFolderIsRefusedBeforeTheFilesystemIsAsked(t *testing.T) {
	cases := map[string]func(s *brokenRemoteScene) string{
		"a whole disk":    func(s *brokenRemoteScene) string { return filepath.VolumeName(s.parent) + string(os.PathSeparator) },
		"the home folder": func(s *brokenRemoteScene) string { return filepath.Join(s.parent, "home") },
		"a home folder that cannot be read": func(s *brokenRemoteScene) string {
			s.user.home = errRefused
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

func TestARemoteVaultInsideAVaultIsRefusedBeforeItsFolderIsMade(t *testing.T) {
	s := newBrokenRemoteScene(t)
	parent, err := filepath.EvalSymlinks(s.parent)
	if err != nil {
		t.Fatal(err)
	}
	existing := filepath.Join(parent, "Existing")
	if err := s.open(t, existing); err != nil {
		t.Fatal(err)
	}
	s.folders.fails["create"] = errRefused

	err = s.open(t, filepath.Join(existing, "Notes"))

	var overlap *domain.OverlapError
	if !errors.As(err, &overlap) || !overlap.IsInside || overlap.Vault.Path != existing {
		t.Errorf("the error is %v, want the vault at %s around the path", err, existing)
	}
}

func TestASuggestedFolderIsNoSuggestionWhenTheMachineFails(t *testing.T) {
	parent := t.TempDir()
	documents := filepath.Join(parent, "Documents")
	asked := &[]string{}
	cases := map[string]*vaults.SuggestVaultPath{
		"the Documents folder": vaults.NewSuggestVaultPath(func() string { return "" },
			brokenUser{documents: errRefused}, vaultfolder.Folders{}, vaultfolder.Folders{}),
		"the folder": vaults.NewSuggestVaultPath(func() string { return "" },
			fixedFolders{home: parent, documents: documents}, vaultfolder.Folders{},
			brokenFolders{fails: map[string]error{"state " + filepath.Join(documents, "Notes"): errRefused}, asked: asked}),
	}

	for name, suggest := range cases {
		got, err := suggest.Execute("Notes", "")

		if !errors.Is(err, errRefused) || got != (vaults.SuggestedPath{}) {
			t.Errorf("%s: the suggestion is %+v and the error %v, want none and the reason", name, got, err)
		}
	}
}

func TestASuggestedFolderIsACleanPath(t *testing.T) {
	suggest, _ := newSuggestion(t.TempDir(), "")
	chosen := filepath.Join(t.TempDir(), "Music")

	got, err := suggest.Execute("Notes", chosen+string(os.PathSeparator)+"."+string(os.PathSeparator))

	if err != nil {
		t.Fatal(err)
	}
	if got.Folder != chosen || got.Path != filepath.Join(chosen, "Notes") {
		t.Errorf("the suggestion is %+v, want Notes in %s", got, chosen)
	}
}

func TestAControlCharacterInANameIsNoPartOfTheFolderName(t *testing.T) {
	suggest, documents := newSuggestion(t.TempDir(), "")

	got, err := suggest.Execute("Field\tnotes", "")

	if err != nil {
		t.Fatal(err)
	}
	if got.Path != filepath.Join(documents, "Field-notes") {
		t.Errorf("the path is %q, want the folder Field-notes", got.Path)
	}
}
