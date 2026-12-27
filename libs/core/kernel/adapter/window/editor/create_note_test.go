package editor_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

func fileAt(t *testing.T, root, path string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(raw)
}

// TestANoteIsMadeCarryingTheLinkThatRelatesIt. A note created in relation to
// another carries the link itself: the link is in the created note, so one write
// completes the join.
func TestANoteIsMadeCarryingTheLinkThatRelatesIt(t *testing.T) {
	t.Parallel()
	f := openWindow(t, nil, map[string]string{
		"Ontology.md": "---\ntitle: Ontology\n---\n\n# Ontology\n",
	})

	answer, err := f.client.CreateNote(t.Context(), connect.NewRequest(&v1.CreateNoteRequest{
		Title: "Entropy",
		Links: []*v1.Link{{To: "Ontology.md", Role: v1.Role_ROLE_PARENT}},
	}))
	if err != nil {
		t.Fatal(err)
	}
	if code := answer.Msg.GetError(); code != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		t.Fatalf("the note failed: %v", code)
	}
	if path := answer.Msg.GetPath(); path != "Entropy.md" {
		t.Fatalf("the note was filed at %q", path)
	}

	made := fileAt(t, f.root, "Entropy.md")
	if !strings.Contains(made, "to: Ontology") {
		t.Errorf("the note carries no link to the note it was made from:\n%s", made)
	}
	if !strings.Contains(made, "role: parent") {
		t.Errorf("the link does not relate the note it was made from as its parent:\n%s", made)
	}
	if !strings.Contains(made, "id: ") {
		t.Errorf("a note the application made carries no identifier:\n%s", made)
	}
}

// TestANoteMadeInTheChildRelationIsTheParentsChild. The relation is written as
// the link in the new note, and the link's role places each of the two notes.
func TestANoteMadeInTheChildRelationIsTheParentsChild(t *testing.T) {
	t.Parallel()
	f := openWindow(t, nil, map[string]string{
		"Ontology.md": "---\ntitle: Ontology\n---\n\n# Ontology\n",
	})

	answer, err := f.client.CreateNote(t.Context(), connect.NewRequest(&v1.CreateNoteRequest{
		Title: "Entropy",
		Links: []*v1.Link{{To: "Ontology.md", Role: v1.Role_ROLE_CHILD, Label: "follows from"}},
	}))
	if err != nil {
		t.Fatal(err)
	}

	made := fileAt(t, f.root, answer.Msg.GetPath())
	if !strings.Contains(made, "role: child") {
		t.Errorf("the link does not relate the note it was made from as its child:\n%s", made)
	}
	if !strings.Contains(made, "label: follows from") {
		t.Errorf("what the user wrote on the link is not in the note:\n%s", made)
	}
}

// TestCreateNote_UsesRequestedFolder. The user's folder arrangement is followed
// and not altered.
func TestCreateNote_UsesRequestedFolder(t *testing.T) {
	t.Parallel()
	f := openWindow(t, nil, map[string]string{
		"physics/Ontology.md": "---\ntitle: Ontology\n---\n\n# Ontology\n",
	})

	answer, err := f.client.CreateNote(t.Context(), connect.NewRequest(&v1.CreateNoteRequest{
		Title: "Entropy",
		Path:  "physics",
		Links: []*v1.Link{{To: "physics/Ontology.md", Role: v1.Role_ROLE_PARENT}},
	}))
	if err != nil {
		t.Fatal(err)
	}
	if path := answer.Msg.GetPath(); path != "physics/Entropy.md" {
		t.Fatalf("the note was filed at %q", path)
	}
	// The link is written by the other note's name, which is what carries across
	// folders.
	if made := fileAt(t, f.root, "physics/Entropy.md"); !strings.Contains(made, "to: Ontology") {
		t.Errorf("the link was not written by name:\n%s", made)
	}
}

// TestANoteMadeIsInTheIndexBeforeTheAnswerComesBack. The note is indexed before
// the response returns.
func TestANoteMadeIsInTheIndexBeforeTheAnswerReachesBack(t *testing.T) {
	t.Parallel()
	f := openWindow(t, nil, map[string]string{
		"Ontology.md": "---\ntitle: Ontology\n---\n\n# Ontology\n",
	})

	if _, err := f.client.CreateNote(t.Context(), connect.NewRequest(&v1.CreateNoteRequest{
		Title: "Entropy",
		Links: []*v1.Link{{To: "Ontology.md", Role: v1.Role_ROLE_PARENT}},
	})); err != nil {
		t.Fatal(err)
	}

	found, err := f.index.Notes().Queries().GetNotes(t.Context(), f.installation.GetCurrentVault().ID, []string{"Entropy.md"})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 1 || found["Entropy.md"].Title != "Entropy" {
		t.Errorf("the index answers %v for a note that was just made", found)
	}
}

// TestANoteMadeWhereOneAlreadyIsIsRefused. Whether the path was free is the
// filesystem's to answer at the moment the file is made, and what is there is
// left currently.
func TestANoteMadeWhereOneAlreadyIsIsRefused(t *testing.T) {
	t.Parallel()
	const target = "---\ntitle: Ontology\n---\n\n# Ontology\n"
	f := openWindow(t, nil, map[string]string{"Ontology.md": target})

	answer, err := f.client.CreateNote(t.Context(), connect.NewRequest(&v1.CreateNoteRequest{
		Title: "Ontology",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if code := answer.Msg.GetError(); code != v1.ErrorCode_ERROR_CODE_ALREADY_EXISTS {
		t.Errorf("a name already taken was answered with %v", code)
	}
	if answer.Msg.GetPath() != "" {
		t.Errorf("a note that was not made was filed at %q", answer.Msg.GetPath())
	}
	if now := fileAt(t, f.root, "Ontology.md"); now != target {
		t.Errorf("the note that was already there was written:\n%s", now)
	}
}

// TestALinkNamingNoRoleLeavesNoNote. A link the application acts on carries one
// of the roles the schema names, and the error comes before the file does.
func TestALinkNamingNoRolePreservesNoNote(t *testing.T) {
	t.Parallel()
	f := openWindow(t, nil, map[string]string{
		"Ontology.md": "---\ntitle: Ontology\n---\n\n# Ontology\n",
	})

	_, err := f.client.CreateNote(t.Context(), connect.NewRequest(&v1.CreateNoteRequest{
		Title: "Entropy",
		Links: []*v1.Link{{To: "Ontology.md", Role: v1.Role_ROLE_UNSPECIFIED}},
	}))
	if connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("a link with no role was answered with %v", err)
	}
	if _, err := os.Stat(filepath.Join(f.root, "Entropy.md")); err == nil {
		t.Error("a note was made for a link that cannot be written")
	}
}

// TestANoteIsMadeUnderTheNoteItWasMadeFromAndNotItsNamesake. A name resolves as
// an exact path from the root before it resolves as a related note, so a note
// created from one of two notes sharing a name carries the path of its origin.
// Resolving by name alone attaches the note to the other one, and the graph
// omits it.
func TestANoteIsMadeBelowTheNoteItWasMadeFromAndNotItsNamesake(t *testing.T) {
	t.Parallel()
	f := openWindow(t, nil, nil)
	// Both are made through the window, which is what puts them in the index:
	// the vault is scanned at startup, and a test is not started.
	for _, folder := range []string{"", "physics"} {
		if _, err := f.client.CreateNote(t.Context(), connect.NewRequest(&v1.CreateNoteRequest{
			Title: "Ontology", Path: folder,
		})); err != nil {
			t.Fatal(err)
		}
	}

	answer, err := f.client.CreateNote(t.Context(), connect.NewRequest(&v1.CreateNoteRequest{
		Title: "Entropy",
		Path:  "physics",
		Links: []*v1.Link{{To: "physics/Ontology.md", Role: v1.Role_ROLE_PARENT}},
	}))
	if err != nil {
		t.Fatal(err)
	}

	if made := fileAt(t, f.root, answer.Msg.GetPath()); !strings.Contains(made, "to: physics/Ontology") {
		t.Errorf("the link was written by a name two notes answer to:\n%s", made)
	}

	center, err := f.client.ListRelatedNotes(t.Context(),
		connect.NewRequest(&v1.ListRelatedNotesRequest{Paths: []string{"physics/Ontology.md"}}))
	if err != nil {
		t.Fatal(err)
	}
	var children []string
	for _, related := range graphOf(t, center.Msg).GetRelatedNotes() {
		if related.GetRelation() == v1.Relation_RELATION_CHILD {
			children = append(children, related.GetNote().GetPath())
		}
	}
	if len(children) != 1 || children[0] != "physics/Entropy.md" {
		t.Errorf("the note it was made from has children %v, want the note just made", children)
	}
}

// TestEveryRoleTheSchemaNamesIsWrittenUnderThatWord. The wire and the core call
// a link's role by one word, so the role a request names is the role the note
// is returned carrying.
func TestEveryRoleTheSchemaNamesIsSavedBelowThatWord(t *testing.T) {
	t.Parallel()
	for _, one := range []struct {
		role v1.Role
		word string
	}{
		{v1.Role_ROLE_PARENT, "parent"},
		{v1.Role_ROLE_CHILD, "child"},
		{v1.Role_ROLE_JUMP, "jump"},
		{v1.Role_ROLE_REF, "ref"},
		{v1.Role_ROLE_ATTACHMENT, "attachment"},
	} {
		t.Run(one.word, func(t *testing.T) {
			f := openWindow(t, nil, map[string]string{
				"Ontology.md": "---\ntitle: Ontology\n---\n\n# Ontology\n",
			})

			answer, err := f.client.CreateNote(t.Context(), connect.NewRequest(&v1.CreateNoteRequest{
				Title: "Entropy",
				Links: []*v1.Link{{To: "Ontology.md", Role: one.role}},
			}))
			if err != nil {
				t.Fatal(err)
			}

			made := fileAt(t, f.root, answer.Msg.GetPath())
			if !strings.Contains(made, "role: "+one.word) {
				t.Errorf("the link does not carry the %s role:\n%s", one.word, made)
			}
		})
	}
}

// The window renders the vault as folders and files and supports moving them;
// it reports vault state for both.
