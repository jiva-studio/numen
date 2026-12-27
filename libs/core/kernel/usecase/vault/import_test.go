package vault_test

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwriter"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
	vaults "github.com/jiva-studio/numen/libs/core/kernel/usecase/vault"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func createOutsideFolder(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, body := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func readArrivedFile(t *testing.T, root, path string) string {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
	if err != nil {
		t.Fatalf("%s did not arrive: %v", path, err)
	}
	return string(body)
}

// Files dropped onto a folder are copied into it, whatever their kind, and the
// source files stay in place.
func TestFilesAreBroughtIntoTheFolderTheyWereReleasedOver(t *testing.T) {
	t.Parallel()
	v := vaulttest.NewVault(t, map[string]string{"physics/Entropy.md": "# Entropy\n"})
	from := createOutsideFolder(t, map[string]string{"Cover.png": "PNG", "Notes.md": "# Notes\n"})
	bring := vaults.NewImport(vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}, filesystem.ImportedFiles{})

	brought, err := bring.Execute(t.Context(), v, "physics", []string{
		filepath.Join(from, "Cover.png"),
		filepath.Join(from, "Notes.md"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(brought.Errors) != 0 {
		t.Fatalf("files stayed outside: %v", brought.Errors)
	}

	if body := readArrivedFile(t, v.Path, "physics/Cover.png"); body != "PNG" {
		t.Errorf("the picture arrived as %q", body)
	}
	if body := readArrivedFile(t, v.Path, "physics/Notes.md"); body != "# Notes\n" {
		t.Errorf("the note arrived as %q", body)
	}
	if _, err := os.Stat(filepath.Join(from, "Cover.png")); err != nil {
		t.Errorf("what was let go of did not stay where it was: %v", err)
	}
}

// A folder arrives with everything under it, and an empty folder inside it is
// still a folder.
func TestAFolderIsBroughtInWhole(t *testing.T) {
	t.Parallel()
	v := vaulttest.NewVault(t, nil)
	from := createOutsideFolder(t, map[string]string{
		"scans/Cover.png":       "PNG",
		"scans/pages/One.png":   "ONE",
		"scans/pages/Two.png":   "TWO",
		"scans/read/Kelvin.txt": "KELVIN",
	})
	if err := os.MkdirAll(filepath.Join(from, "scans", "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	bring := vaults.NewImport(vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}, filesystem.ImportedFiles{})

	brought, err := bring.Execute(t.Context(), v, "", []string{filepath.Join(from, "scans")})
	if err != nil {
		t.Fatal(err)
	}
	if len(brought.Errors) != 0 {
		t.Fatalf("files stayed outside: %v", brought.Errors)
	}
	// Four files, and the folder itself with the three under it.
	if len(brought.Imported) != 8 {
		t.Errorf("%d files and folders landed", len(brought.Imported))
	}

	if body := readArrivedFile(t, v.Path, "scans/pages/Two.png"); body != "TWO" {
		t.Errorf("a file under the folder arrived as %q", body)
	}
	info, err := os.Stat(filepath.Join(v.Path, "scans", "empty"))
	if err != nil || !info.IsDir() {
		t.Errorf("the empty folder did not arrive: %v", err)
	}
}

// A name that already exists in the folder is a conflict only the user can
// resolve; that file is skipped and the rest are copied.
func TestANameAlreadyThereIsRefusedAndTheRestArrive(t *testing.T) {
	t.Parallel()
	v := vaulttest.NewVault(t, map[string]string{"Cover.png": "MINE"})
	from := createOutsideFolder(t, map[string]string{"Cover.png": "THEIRS", "Kelvin.md": "# Kelvin\n"})
	bring := vaults.NewImport(vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}, filesystem.ImportedFiles{})

	brought, err := bring.Execute(t.Context(), v, "", []string{
		filepath.Join(from, "Cover.png"),
		filepath.Join(from, "Kelvin.md"),
	})
	if err != nil {
		t.Fatal(err)
	}

	if len(brought.Errors) != 1 || brought.Errors[0].Name != "Cover.png" {
		t.Fatalf("what stayed outside: %v", brought.Errors)
	}
	if !errors.Is(brought.Errors[0].Why, vault.ErrAlreadyExists) {
		t.Errorf("the error: want ErrAlreadyExists, got %v", brought.Errors[0].Why)
	}
	if body := readArrivedFile(t, v.Path, "Cover.png"); body != "MINE" {
		t.Errorf("the file that was there was replaced with %q", body)
	}
	if body := readArrivedFile(t, v.Path, "Kelvin.md"); body != "# Kelvin\n" {
		t.Errorf("the note beside it arrived as %q", body)
	}
}

// the disk lasted.
func TestAFolderContainingTheVaultIsRefused(t *testing.T) {
	t.Parallel()
	v := vaulttest.NewVault(t, nil)
	bring := vaults.NewImport(vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}, filesystem.ImportedFiles{})

	brought, err := bring.Execute(t.Context(), v, "", []string{filepath.Dir(v.Path)})
	if err != nil {
		t.Fatal(err)
	}
	if len(brought.Errors) != 1 {
		t.Fatalf("what stayed outside: %v", brought.Errors)
	}
	if len(brought.Imported) != 0 {
		t.Errorf("%d files landed", len(brought.Imported))
	}
}

// shallowWriters is a set of writers that refuse to make more than a few folders, so
// a copy that runs away ends after a few levels.
type shallowWriters struct {
	vaultwriter.VaultWriters
	made *atomic.Int32
}

func (s shallowWriters) OpenFolderWriter(v domain.Vault) (vaultport.FolderWriter, error) {
	w, err := s.VaultWriters.OpenFolderWriter(v)
	return shallowWriter{FolderWriter: w, made: s.made}, err
}

type shallowWriter struct {
	vaultport.FolderWriter
	made *atomic.Int32
}

func (s shallowWriter) MakeFolder(ctx context.Context, path string) error {
	if s.made.Add(1) > 4 {
		return errTooManyFolders
	}
	return s.FolderWriter.MakeFolder(ctx, path)
}

var errTooManyFolders = errors.New("more than four folders made")

func TestImportRefusesAFolderDroppedIntoItself(t *testing.T) {
	t.Parallel()
	for _, into := range []string{"A", "A/B"} {
		t.Run("onto "+into, func(t *testing.T) {
			t.Parallel()
			v := vaulttest.NewVault(t, map[string]string{"A/Entropy.md": "# Entropy\n", "A/B/Kelvin.md": "# Kelvin\n"})
			made := &atomic.Int32{}
			bring := vaults.NewImport(
				shallowWriters{VaultWriters: vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}, made: made},
				filesystem.ImportedFiles{},
			)

			brought, err := bring.Execute(t.Context(), v, into, []string{filepath.Join(v.Path, "A")})
			if err != nil {
				t.Fatal(err)
			}

			if n := made.Load(); n != 0 {
				t.Errorf("folder A dropped onto %s was copied into itself: %d folders made, imported %v", into, n, brought.Imported)
			}
			if len(brought.Errors) != 1 || brought.Errors[0].Name != "A" {
				t.Errorf("want one failure for A, got %v", brought.Errors)
			}
			if _, err := os.Stat(filepath.Join(v.Path, filepath.FromSlash(into), "A")); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("%s/A exists in the vault: %v", into, err)
			}
		})
	}
}

func TestImportCopiesAVaultFolderDroppedOntoASibling(t *testing.T) {
	t.Parallel()
	v := vaulttest.NewVault(t, map[string]string{"A/Entropy.md": "# Entropy\n", "C/Kelvin.md": "# Kelvin\n"})
	bring := vaults.NewImport(vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}, filesystem.ImportedFiles{})

	brought, err := bring.Execute(t.Context(), v, "C", []string{filepath.Join(v.Path, "A")})
	if err != nil {
		t.Fatal(err)
	}

	if len(brought.Errors) != 0 {
		t.Fatalf("A stayed outside C: %v", brought.Errors)
	}
	if body := readArrivedFile(t, v.Path, "C/A/Entropy.md"); body != "# Entropy\n" {
		t.Errorf("the note arrived as %q", body)
	}
	if body := readArrivedFile(t, v.Path, "A/Entropy.md"); body != "# Entropy\n" {
		t.Errorf("the source note became %q", body)
	}
}

func isolateHome(t *testing.T) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
}

// unwritable is a set of writers that cannot open any vault for moving or filling.
type unwritable struct {
	err error
}

func (u unwritable) OpenFolderWriter(domain.Vault) (vaultport.FolderWriter, error) { return nil, u.err }

func (u unwritable) OpenFileMover(domain.Vault) (vaultport.FileMover, error) { return nil, u.err }

// flawed is a machine supplying files, with the failures it is configured to produce.
type flawed struct {
	handedOver
	statFails map[string]error
	listFails map[string]error
	openFails map[string]error
	onList    func()
	neither   map[string]bool
}

func (f flawed) GetImportedFile(ctx context.Context, handle string) (vault.ImportedFile, error) {
	if f.neither[handle] {
		return vault.ImportedFile{Name: f.names[handle], Handle: handle}, nil
	}
	if err := f.statFails[handle]; err != nil {
		return vault.ImportedFile{}, err
	}
	return f.handedOver.GetImportedFile(ctx, handle)
}

func (f flawed) List(ctx context.Context, handle string) ([]vault.ImportedFile, error) {
	if f.onList != nil {
		f.onList()
	}
	if err := f.listFails[handle]; err != nil {
		return nil, err
	}
	return f.handedOver.List(ctx, handle)
}

func (f flawed) Open(ctx context.Context, handle string) (io.ReadCloser, error) {
	if err := f.openFails[handle]; err != nil {
		return nil, err
	}
	return f.handedOver.Open(ctx, handle)
}

func aFolderOfTwo() handedOver {
	return handedOver{
		names: map[string]string{
			"content://held/1": "scans",
			"content://held/2": "Cover.png",
			"content://held/3": "Kelvin.md",
		},
		bodies: map[string]string{
			"content://held/2": "PNG",
			"content://held/3": "# Kelvin\n",
		},
		holding: map[string][]string{
			"content://held/1": {"content://held/2", "content://held/3"},
		},
	}
}

// Nothing passed is nothing done, whether or not the vault can be written.
func TestNothingHandedOverIsNothingCompleted(t *testing.T) {
	isolateHome(t)
	v := vaulttest.NewVault(t, nil)
	bring := vaults.NewImport(unwritable{err: errors.New("the vault cannot be written")}, filesystem.ImportedFiles{})

	brought, err := bring.Execute(t.Context(), v, "", nil)
	if err != nil {
		t.Fatalf("an empty drop failed: %v", err)
	}
	if len(brought.Imported) != 0 || len(brought.Errors) != 0 {
		t.Errorf("an empty drop came to %+v", brought)
	}
}

// A vault that cannot be written takes nothing, and the caller receives the reason.
func TestAVaultThatCannotBeSavedIsAnError(t *testing.T) {
	isolateHome(t)
	v := vaulttest.NewVault(t, nil)
	cannot := errors.New("the vault cannot be written")
	bring := vaults.NewImport(unwritable{err: cannot}, aFolderOfTwo())

	brought, err := bring.Execute(t.Context(), v, "", []string{"content://held/2"})
	if !errors.Is(err, cannot) {
		t.Fatalf("got %v", err)
	}
	if len(brought.Errors) != 0 {
		t.Errorf("the rejection was reported as a file: %v", brought.Errors)
	}
}

// A handle that cannot be read stays outside under the error it gave.
func TestAHandleThatCannotBeReadStaysOutsideWithItsError(t *testing.T) {
	isolateHome(t)
	v := vaulttest.NewVault(t, nil)
	removed := errors.New("the file is gone")
	machine := flawed{
		handedOver: handedOver{names: map[string]string{"content://held/9": "Gone.png"}},
		statFails:  map[string]error{"content://held/9": removed},
	}
	bring := vaults.NewImport(vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}, machine)

	brought, err := bring.Execute(t.Context(), v, "", []string{"content://held/9"})
	if err != nil {
		t.Fatal(err)
	}
	if len(brought.Errors) != 1 || brought.Errors[0].Name != "Gone.png" || !errors.Is(brought.Errors[0].Why, removed) {
		t.Errorf("what stayed outside: %+v", brought.Errors)
	}
	if len(brought.Imported) != 0 {
		t.Errorf("what landed: %v", brought.Imported)
	}
}

// A folder whose name a file of the vault already carries stays outside whole.
func TestAFolderOntoAFileOfTheSameNameStaysOutside(t *testing.T) {
	isolateHome(t)
	v := vaulttest.NewVault(t, map[string]string{"scans": "a file"})
	bring := vaults.NewImport(vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}, aFolderOfTwo())

	brought, err := bring.Execute(t.Context(), v, "", []string{"content://held/1"})
	if err != nil {
		t.Fatal(err)
	}
	if len(brought.Errors) != 1 || !errors.Is(brought.Errors[0].Why, vault.ErrAlreadyExists) {
		t.Fatalf("what stayed outside: %+v", brought.Errors)
	}
	if len(brought.Imported) != 0 {
		t.Errorf("what landed: %v", brought.Imported)
	}
}

// A folder that cannot be listed has arrived and holds nothing, and it is
// named with the error.
func TestAFolderThatCannotBeListedIsNamedWithTheError(t *testing.T) {
	isolateHome(t)
	v := vaulttest.NewVault(t, nil)
	unlistable := errors.New("the folder cannot be listed")
	machine := flawed{
		handedOver: aFolderOfTwo(),
		listFails:  map[string]error{"content://held/1": unlistable},
	}
	bring := vaults.NewImport(vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}, machine)

	brought, err := bring.Execute(t.Context(), v, "", []string{"content://held/1"})
	if err != nil {
		t.Fatal(err)
	}
	if len(brought.Errors) != 1 || brought.Errors[0].Name != "scans" || !errors.Is(brought.Errors[0].Why, unlistable) {
		t.Errorf("what stayed outside: %+v", brought.Errors)
	}
}

// One file of a folder that cannot be read leaves the others to arrive, and is
// named under its own name.
func TestOneFileOfAFolderThatCannotBeReadIsNamedAndTheRestArrive(t *testing.T) {
	isolateHome(t)
	v := vaulttest.NewVault(t, nil)
	denied := errors.New("the file is not readable")
	machine := flawed{
		handedOver: aFolderOfTwo(),
		openFails:  map[string]error{"content://held/2": denied},
	}
	bring := vaults.NewImport(vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}, machine)

	brought, err := bring.Execute(t.Context(), v, "", []string{"content://held/1"})
	if err != nil {
		t.Fatal(err)
	}
	if len(brought.Errors) != 1 || brought.Errors[0].Name != "Cover.png" || !errors.Is(brought.Errors[0].Why, denied) {
		t.Fatalf("what stayed outside: %+v", brought.Errors)
	}
	if _, err := os.Stat(filepath.Join(v.Path, "scans", "Cover.png")); err == nil {
		t.Error("the file that could not be read arrived")
	}
	if body := readArrivedFile(t, v.Path, "scans/Kelvin.md"); body != "# Kelvin\n" {
		t.Errorf("the note beside it arrived as %q", body)
	}
}

// A file entry of a folder that cannot be examined is named under its own name.
func TestAnEntryOfAFolderThatCannotBeExaminedIsNamed(t *testing.T) {
	isolateHome(t)
	v := vaulttest.NewVault(t, nil)
	removed := errors.New("the entry is gone")
	machine := flawed{
		handedOver: aFolderOfTwo(),
		statFails:  map[string]error{"content://held/3": removed},
	}
	bring := vaults.NewImport(vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}, machine)

	brought, err := bring.Execute(t.Context(), v, "", []string{"content://held/1"})
	if err != nil {
		t.Fatal(err)
	}
	if len(brought.Errors) != 1 || brought.Errors[0].Name != "Kelvin.md" || !errors.Is(brought.Errors[0].Why, removed) {
		t.Errorf("what stayed outside: %+v", brought.Errors)
	}
}

// Something that is neither a file nor a folder is excluded and reported.
func TestSomethingNeitherFileNorFolderStaysOutside(t *testing.T) {
	isolateHome(t)
	v := vaulttest.NewVault(t, nil)
	machine := flawed{
		handedOver: handedOver{names: map[string]string{"content://held/7": "Socket"}},
		neither:    map[string]bool{"content://held/7": true},
	}
	bring := vaults.NewImport(vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}, machine)

	brought, err := bring.Execute(t.Context(), v, "", []string{"content://held/7"})
	if err != nil {
		t.Fatal(err)
	}
	if len(brought.Errors) != 1 || brought.Errors[0].Why == nil ||
		!strings.Contains(brought.Errors[0].Why.Error(), "neither a file nor a folder") {
		t.Errorf("what stayed outside: %+v", brought.Errors)
	}
	if len(brought.Imported) != 0 {
		t.Errorf("what landed: %v", brought.Imported)
	}
}
