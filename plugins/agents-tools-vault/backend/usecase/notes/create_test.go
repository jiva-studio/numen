package notes_test

import (
	"errors"
	"maps"
	"reflect"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/usecase/notes"
)

const linkedNote = "---\nlinks:\n  - to: Carnot\n    role: child\n---\n"

func newCreator(vault *testsupport.Vault, arranger *testsupport.Arranger) *notes.Creator {
	return notes.NewCreator(notes.New(vault, vault, vault, &stubResolver{}), arranger, arranger)
}

func TestCreateWritesTheNoteInTheFolderAndIndexesIt(t *testing.T) {
	for _, c := range []struct{ title, folder, path, content string }{
		{"Gravity", "", "Gravity.md", "Gravity attracts.\n"},
		{" Gravity ", "/", "Gravity.md", "Gravity attracts.\n"},
		{"Gravity", "/Forces/", "Forces/Gravity.md", "Gravity attracts.\n"},
		{"Mass: rest", "", "Mass- rest.md", "---\ntitle: 'Mass: rest'\n---\nGravity attracts.\n"},
	} {
		t.Run(c.title+" in "+c.folder, func(t *testing.T) {
			vault := testsupport.NewVault(map[string]string{})

			got, err := newCreator(vault, &testsupport.Arranger{}).Create(t.Context(), notes.NewNote{
				Title: c.title, Folder: c.folder, Text: "Gravity attracts.",
			})
			if err != nil {
				t.Fatal(err)
			}

			if want := map[string]string{c.path: c.content}; !maps.Equal(vault.Notes, want) {
				t.Errorf("the vault has %q, want %q", vault.Notes, want)
			}
			want := notes.WrittenNote{Path: c.path, Fingerprint: domain.HashContent([]byte(c.content)), Bytes: len(c.content)}
			if got != want {
				t.Errorf("Create gave %+v, want %+v", got, want)
			}
			if !reflect.DeepEqual(vault.Scanned, [][]string{{c.path}}) {
				t.Errorf("the index read %v, want %s", vault.Scanned, c.path)
			}
		})
	}
}

func TestCreateRejectsANoteItCannotWriteAndChangesNothing(t *testing.T) {
	for name, c := range map[string]struct {
		in   notes.NewNote
		want string
	}{
		"no title":                      {notes.NewNote{Title: " ", Text: "Heat."}, "title is required"},
		"a title that names no file":    {notes.NewNote{Title: "..."}, "... is not created"},
		"a text that is a frontmatter":  {notes.NewNote{Title: "Heat", Text: "---\ntitle: Heat\n---\nHeat."}, "frontmatter"},
		"a role without a related note": {notes.NewNote{Title: "Heat", Role: "child"}, "role needs a related note"},
		"a role that is no connection":  {notes.NewNote{Title: "Heat", Related: "Carnot.md", Role: "ref"}, "use parent, child or jump"},
		"a note that exists":            {notes.NewNote{Title: "Carnot", Text: "Heat."}, "Carnot.md cannot be created"},
	} {
		t.Run(name, func(t *testing.T) {
			vault := testsupport.NewVault(map[string]string{"Carnot.md": "An ideal engine.\n"})
			arranger := &testsupport.Arranger{}

			_, err := newCreator(vault, arranger).Create(t.Context(), c.in)

			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("Create gave the error %v, want %q in it", err, c.want)
			}
			if vault.Notes["Carnot.md"] != "An ideal engine.\n" || len(vault.Notes) != 1 || len(arranger.Calls) != 0 {
				t.Errorf("the vault has %q and the host got %v, want nothing changed", vault.Notes, arranger.Calls)
			}
		})
	}
}

func TestCreateConnectsTheNoteAndWritesItWhereItEndsUp(t *testing.T) {
	create := testsupport.Call{"CreateRelatedNote", "Thermo/Carnot.md", domain.RoleParent, "Engines"}
	move := testsupport.Call{"MoveNotes", []string{"Thermo/Engines.md"}, "Laws"}
	for name, c := range map[string]struct {
		folder  string
		moves   []host.NoteMove
		path    string
		content string
		calls   []testsupport.Call
	}{
		"without a folder":         {"", nil, "Thermo/Engines.md", linkedNote, []testsupport.Call{create}},
		"in the folder it is in":   {"/Thermo/", nil, "Thermo/Engines.md", linkedNote, []testsupport.Call{create}},
		"in another folder":        {"Laws", []host.NoteMove{{Move: domain.MoveResult{To: "Laws/Engines.md", IsMoved: true}}}, "Laws/Engines.md", linkedNote, []testsupport.Call{create, move}},
		"when the host moves none": {"Laws", []host.NoteMove{{}}, "Thermo/Engines.md", linkedNote, []testsupport.Call{create, move}},
	} {
		t.Run(name, func(t *testing.T) {
			vault := testsupport.NewVault(map[string]string{c.path: c.content})
			arranger := &testsupport.Arranger{RelatedPath: "Thermo/Engines.md", Moves: c.moves}

			got, err := newCreator(vault, arranger).Create(t.Context(), notes.NewNote{
				Title: "Engines", Folder: c.folder, Text: "Engines turn heat into work.", Related: "Thermo/Carnot.md", Role: "parent",
			})
			if err != nil {
				t.Fatal(err)
			}

			if want := linkedNote + "Engines turn heat into work.\n"; got.Path != c.path || vault.Notes[c.path] != want {
				t.Errorf("Create gave %+v and wrote %q, want %s with %q", got, vault.Notes[c.path], c.path, want)
			}
			if !reflect.DeepEqual(arranger.Calls, c.calls) {
				t.Errorf("the host got %v, want %v", arranger.Calls, c.calls)
			}
		})
	}
}

func TestCreateOfAConnectedNoteAtTheRootMovesItOnlyToAnotherFolder(t *testing.T) {
	vault := testsupport.NewVault(map[string]string{"Engines.md": linkedNote})
	arranger := &testsupport.Arranger{RelatedPath: "Engines.md"}

	got, err := newCreator(vault, arranger).Create(t.Context(), notes.NewNote{Title: "Engines", Folder: "/", Related: "Carnot.md", Role: "jump"})

	if err != nil || got.Path != "Engines.md" || len(arranger.Calls) != 1 {
		t.Errorf("Create gave %+v, %v and the host got %v, want Engines.md and no move", got, err, arranger.Calls)
	}
}

func TestCreateReportsWhereAConnectedNoteStayedWhenItCannotBeMoved(t *testing.T) {
	errMove := errors.New("the folder is locked")
	for name, moves := range map[string][]host.NoteMove{
		"the move fails":           {{Err: errMove}},
		"the host returns no move": {},
	} {
		t.Run(name, func(t *testing.T) {
			arranger := &testsupport.Arranger{RelatedPath: "Thermo/Engines.md", Moves: moves}

			_, err := newCreator(testsupport.NewVault(nil), arranger).Create(t.Context(), notes.NewNote{
				Title: "Engines", Folder: "Laws", Related: "Thermo/Carnot.md", Role: "parent",
			})

			if err == nil || !strings.Contains(err.Error(), "Thermo/Engines.md was created and cannot be moved to Laws") {
				t.Errorf("Create gave the error %v, want the note that was created named", err)
			}
		})
	}
}

func TestCreateReturnsTheErrorOfTheHostThatDoesNotConnectTheNote(t *testing.T) {
	errHost := errors.New("no such note")
	arranger := &testsupport.Arranger{Err: errHost}

	_, err := newCreator(testsupport.NewVault(nil), arranger).Create(t.Context(), notes.NewNote{
		Title: "Engines", Related: "Thermo/Carnot.md", Role: "parent",
	})

	if !errors.Is(err, errHost) || !strings.Contains(err.Error(), "Engines cannot be created as the parent of Thermo/Carnot.md") {
		t.Errorf("Create gave the error %v, want both notes and the error of the host", err)
	}
}
