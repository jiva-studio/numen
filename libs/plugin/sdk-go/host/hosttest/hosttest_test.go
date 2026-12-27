package hosttest_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
)

func TestAWriteFromAnOldReadIsStale(t *testing.T) {
	ctx := t.Context()
	v := hosttest.New("Physics")
	v.WriteFile("a.md", "one")
	_, old, err := v.Read(ctx, "a.md")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.Write(ctx, "a.md", []byte("two"), old); err != nil {
		t.Fatal(err)
	}

	_, err = v.Write(ctx, "a.md", []byte("three"), old)

	if !errors.Is(err, host.ErrStale) {
		t.Errorf("got %v", err)
	}
}

func TestACreateOverAFileIsOccupied(t *testing.T) {
	v := hosttest.New("Physics")
	v.WriteFile("a.md", "one")

	if err := v.Create(t.Context(), "a.md", nil); !errors.Is(err, host.ErrAlreadyExists) {
		t.Errorf("got %v", err)
	}
	if err := v.Create(t.Context(), "../a.md", nil); !errors.Is(err, host.ErrOutside) {
		t.Errorf("got %v", err)
	}
}

func TestAHiddenVaultAnswersNoVault(t *testing.T) {
	v := hosttest.New("Physics")
	v.Hide()

	if _, err := v.GetVault(t.Context()); !errors.Is(err, host.ErrNoVault) {
		t.Errorf("got %v", err)
	}
}

func TestAnotherVaultIsWorkedByItsIdentity(t *testing.T) {
	ctx := t.Context()
	physics, chemistry := hosttest.New("Physics"), hosttest.New("Chemistry")
	chemistry.WriteFile("a.md", "x")
	physics.LinkBeside(chemistry)

	recognized, err := physics.GetVaults(ctx)
	if err != nil {
		t.Fatal(err)
	}
	_, _, readErr := physics.With("Chemistry").Read(ctx, "a.md")
	_, _, unknown := physics.With("Biology").Read(ctx, "a.md")

	if len(recognized) != 2 || readErr != nil || !errors.Is(unknown, host.ErrUnknownVault) {
		t.Errorf("the vaults were %v, the read gave %v, an unknown vault gave %v", recognized, readErr, unknown)
	}
}

const animal = "---\ntype: form\ntitle: The animal\ncolor: brown\n---\n\n## Layout\n\nname\n"

func TestANoteIsInTheIndexAsSoonAsItsFileIsThere(t *testing.T) {
	ctx := t.Context()
	v := hosttest.New("Physics")
	v.WriteFile("Animal.md", animal)
	v.WriteFile("assets/picture.png", "x")

	notes, err := v.GetNotes(ctx, []string{"Animal.md", "assets/picture.png", "None.md"})
	if err != nil {
		t.Fatal(err)
	}

	if len(notes) != 1 || notes["Animal.md"].Title != "The animal" {
		t.Errorf("got %v", notes)
	}
}

func TestAVaultOnDiskIsChangedByAProgramAdjacentIt(t *testing.T) {
	ctx := t.Context()
	v := hosttest.CreateOnDisk(t, "Physics", map[string]string{"a/Note.md": "# One\n"})
	_, before, err := v.Read(ctx, "a/Note.md")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(v.Vault().Path, "a", "Note.md"), []byte("# Two, longer\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	_, writeErr := v.Write(ctx, "a/Note.md", []byte("# Three\n"), before)
	notes, err := v.GetNotes(ctx, []string{"a/Note.md"})
	if err != nil {
		t.Fatal(err)
	}

	if !errors.Is(writeErr, host.ErrStale) || notes["a/Note.md"].Title != "Note" {
		t.Errorf("the write gave %v and the notes %v", writeErr, notes)
	}
}

func TestACreateOnDiskMakesTheFoldersAndRejectsAFileThatIsThere(t *testing.T) {
	ctx := t.Context()
	v := hosttest.CreateOnDisk(t, "Physics", nil)

	first := v.Create(ctx, "samples/New.md", []byte("# New\n"))
	again := v.Create(ctx, "samples/New.md", []byte("# New\n"))

	body, there := v.ReadContent("samples/New.md")
	if first != nil || !errors.Is(again, host.ErrAlreadyExists) || !there || body != "# New\n" {
		t.Errorf("got %v, %v and %q", first, again, body)
	}
}

func TestHostVault_ReadReturnsConfiguredError(t *testing.T) {
	ctx := t.Context()
	v := hosttest.New("Physics")
	v.WriteFile("a.md", "x")
	testErr := errors.New("permission denied")
	v.Refuse("a.md", testErr)

	_, _, readErr := v.Read(ctx, "a.md")
	v.Refuse("a.md", nil)
	_, _, again := v.Read(ctx, "a.md")

	if !errors.Is(readErr, testErr) || again != nil {
		t.Errorf("got %v and then %v", readErr, again)
	}
}

func TestAFileInAHiddenFolderIsRemainingAloneByTheVault(t *testing.T) {
	ctx := t.Context()
	v := hosttest.CreateOnDisk(t, "Physics", map[string]string{"samples/.Hidden.md": "---\ntype: sample\n---\n"})

	_, statErr := v.StatFile(ctx, "samples/.Hidden.md")
	_, missing := v.StatFile(ctx, "samples/Nothing.md")
	indexed, err := v.GetNotes(ctx, []string{"samples/.Hidden.md"})
	if err != nil {
		t.Fatal(err)
	}

	if !errors.Is(statErr, host.ErrNotANote) || !errors.Is(missing, host.ErrNotExist) || len(indexed) != 0 {
		t.Errorf("got %v, %v and %v", statErr, missing, indexed)
	}
}

func TestVaultsMadeKnownToOneAnotherAreKnownToAll(t *testing.T) {
	ctx := t.Context()
	physics, chemistry, biology := hosttest.New("Physics"), hosttest.New("Chemistry"), hosttest.New("Biology")
	biology.WriteFile("a.md", "x")
	physics.LinkBeside(chemistry)
	chemistry.LinkBeside(biology)

	_, _, reached := chemistry.With("Physics").Read(ctx, "nothing.md")
	_, _, viaPhysics := physics.With("Biology").Read(ctx, "a.md")

	if !errors.Is(reached, host.ErrNotExist) || viaPhysics != nil {
		t.Errorf("got %v and %v", reached, viaPhysics)
	}
}

func TestAVaultWhoseFolderIsMissingRejectsItsFilesAndItsStore(t *testing.T) {
	ctx := t.Context()
	v := hosttest.CreateOnDisk(t, "Physics", map[string]string{"a.md": "x"})
	if err := os.RemoveAll(v.Vault().Path); err != nil {
		t.Fatal(err)
	}

	_, _, readErr := v.Read(ctx, "a.md")
	appendErr := v.Store().Append(ctx, "log", []byte("x"))
	_, listErr := v.Store().List(ctx)
	notes, err := v.GetNotes(ctx, []string{"a.md"})
	if err != nil {
		t.Fatal(err)
	}

	if readErr == nil || errors.Is(readErr, host.ErrNotExist) || appendErr == nil || listErr == nil || len(notes) != 1 {
		t.Errorf("got %v, %v, %v and %v", readErr, appendErr, listErr, notes)
	}
}

// A folder is no file of the vault, as the host answers it.
func TestAFolderOnDiskIsNoFileToStat(t *testing.T) {
	v := hosttest.CreateOnDisk(t, "Physics", map[string]string{"samples/Heat.md": "# Heat\n"})

	_, folderErr := v.StatFile(t.Context(), "samples")
	_, fileErr := v.StatFile(t.Context(), "samples/Heat.md")

	if !errors.Is(folderErr, host.ErrNotANote) || fileErr != nil {
		t.Errorf("a folder answered %v and a file %v", folderErr, fileErr)
	}
}

func TestGetFingerprintNamesANoteByItsExtension(t *testing.T) {
	ctx := t.Context()
	v := hosttest.New("Physics")
	v.WriteFile("a.sample", "one")
	v.WriteFile("b.MD", "two")

	if stat, err := v.StatFile(ctx, "a.sample"); err != nil || stat.Kind != domain.KindFile {
		t.Errorf("fingerprint = %+v, %v, want a file that is not a note", stat, err)
	}
	if stat, err := v.StatFile(ctx, "b.MD"); err != nil || stat.Kind != domain.KindNote {
		t.Errorf("fingerprint = %+v, %v, want a note", stat, err)
	}
}
