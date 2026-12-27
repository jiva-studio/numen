package vault_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultfolder"
	vaults "github.com/jiva-studio/numen/libs/core/kernel/usecase/vault"
)

func TestASuggestedFolderIsNoSuggestionWhenTheMachineFails(t *testing.T) {
	parent := t.TempDir()
	documents := filepath.Join(parent, "Documents")
	asked := &[]string{}
	cases := map[string]*vaults.SuggestVaultPath{
		"the Documents folder": vaults.NewSuggestVaultPath(func() string { return "" },
			brokenUser{documents: errFailed}, vaultfolder.Folders{}, vaultfolder.Folders{}),
		"the folder": vaults.NewSuggestVaultPath(func() string { return "" },
			fixedFolders{home: parent, documents: documents}, vaultfolder.Folders{},
			brokenFolders{fails: map[string]error{"state " + filepath.Join(documents, "Notes"): errFailed}, asked: asked}),
	}

	for name, suggest := range cases {
		got, err := suggest.Execute("Notes", "")

		if !errors.Is(err, errFailed) || got != (vaults.SuggestedPath{}) {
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

func newSuggestion(parent, setting string) (*vaults.SuggestVaultPath, string) {
	documents := filepath.Join(parent, "Documents")
	user := fixedFolders{home: parent, documents: documents}
	return vaults.NewSuggestVaultPath(func() string { return setting }, user, vaultfolder.Folders{}, vaultfolder.Folders{}), documents
}

func TestTheDocumentsFolderIsWhereANewVaultGoesWhenNoFolderIsSet(t *testing.T) {
	suggest, documents := newSuggestion(t.TempDir(), "")

	got, err := suggest.Execute("Notes", "")

	if err != nil {
		t.Fatal(err)
	}
	if got.Folder != documents || got.Path != filepath.Join(documents, "Notes") || got.IsTaken {
		t.Errorf("the suggestion is %+v", got)
	}
}

func TestTheFolderOfTheSettingIsWhereANewVaultGoes(t *testing.T) {
	parent := t.TempDir()
	set := filepath.Join(parent, "Vaults")
	suggest, _ := newSuggestion(parent, set)

	got, err := suggest.Execute("Notes", "")

	if err != nil {
		t.Fatal(err)
	}
	if got.Folder != set || got.Path != filepath.Join(set, "Notes") {
		t.Errorf("the suggestion is %+v, want a path in %s", got, set)
	}
}

func TestATakenNameGetsTheLowestFreeNumber(t *testing.T) {
	parent := t.TempDir()
	suggest, documents := newSuggestion(parent, "")
	for _, name := range []string{"Notes", "Notes 2"} {
		if err := os.MkdirAll(filepath.Join(documents, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	got, err := suggest.Execute("Notes", "")

	if err != nil {
		t.Fatal(err)
	}
	if got.Path != filepath.Join(documents, "Notes 3") || !got.IsTaken {
		t.Errorf("the suggestion is %+v, want Notes 3 and a taken name", got)
	}
}

func TestANameThatCannotNameAFolderIsMadeOneThatCan(t *testing.T) {
	suggest, documents := newSuggestion(t.TempDir(), "")
	cases := map[string]string{"a/b": "a-b", `c:\d`: "c--d", "  ": vaultdomain.DefaultFolderName, "..": vaultdomain.DefaultFolderName, "Plain": "Plain"}

	for name, want := range cases {
		got, err := suggest.Execute(name, "")

		if err != nil {
			t.Fatal(err)
		}
		if got.Path != filepath.Join(documents, want) {
			t.Errorf("%q: the path is %q, want the folder %q", name, got.Path, want)
		}
	}
}

func TestAFolderForNewVaultsThatIsNotAbsoluteIsAnInvalidPath(t *testing.T) {
	suggest, _ := newSuggestion(t.TempDir(), "relative/vaults")

	_, err := suggest.Execute("Notes", "")

	if !errors.Is(err, vaultdomain.ErrInvalidPath) {
		t.Errorf("the error is %v, want ErrInvalidPath", err)
	}
}

func TestATakenNameInTheChosenFolderGetsTheLowestFreeNumberThere(t *testing.T) {
	parent := t.TempDir()
	suggest, documents := newSuggestion(parent, "")
	chosen := filepath.Join(parent, "Music")
	if err := os.MkdirAll(filepath.Join(chosen, "Notes"), 0o755); err != nil {
		t.Fatal(err)
	}

	got, err := suggest.Execute("Notes", chosen)

	if err != nil {
		t.Fatal(err)
	}
	if got.Folder != chosen || got.Path != filepath.Join(chosen, "Notes 2") || !got.IsTaken {
		t.Errorf("the suggestion is %+v, want Notes 2 in %s and not in %s", got, chosen, documents)
	}
}

func TestAChosenFolderThatIsNotAbsoluteIsAnInvalidPath(t *testing.T) {
	suggest, _ := newSuggestion(t.TempDir(), "")

	_, err := suggest.Execute("Notes", "relative/music")

	if !errors.Is(err, vaultdomain.ErrInvalidPath) {
		t.Errorf("the error is %v, want ErrInvalidPath", err)
	}
}
