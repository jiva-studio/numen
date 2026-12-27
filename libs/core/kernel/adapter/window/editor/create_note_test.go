package editor_test

import (
	"os"
	"path/filepath"
	"regexp"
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

func TestCreateNote_WritesTheLinkInTheRequestedFolder(t *testing.T) {
	t.Parallel()
	f := openWindow(t, nil, map[string]string{"physics/Ontology.md": "# Ontology\n"})

	answer, err := f.client.CreateNote(t.Context(), connect.NewRequest(&v1.CreateNoteRequest{
		Title: "Entropy",
		Path:  "physics",
		Links: []*v1.Link{{To: "physics/Ontology.md", Role: v1.Role_ROLE_PARENT, Label: "follows from"}},
	}))
	if err != nil {
		t.Fatal(err)
	}
	if code := answer.Msg.GetError(); code != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		t.Fatalf("the note failed: %v", code)
	}
	if path := answer.Msg.GetPath(); path != "physics/Entropy.md" {
		t.Fatalf("the note was filed at %q", path)
	}
	made := fileAt(t, f.root, "physics/Entropy.md")
	if !regexp.MustCompile(`(?m)^id: \S+$`).MatchString(made) {
		t.Errorf("the note carries no identifier:\n%s", made)
	}
	for _, want := range []string{"to: Ontology", "role: parent", "label: follows from"} {
		if !strings.Contains(made, want) {
			t.Errorf("the note is missing %q:\n%s", want, made)
		}
	}
}

// The wire and the core name the role of a link by the same word.
func TestCreateNote_WritesEveryRole(t *testing.T) {
	t.Parallel()
	f := openWindow(t, nil, map[string]string{"Ontology.md": "# Ontology\n"})

	for role, word := range map[v1.Role]string{
		v1.Role_ROLE_PARENT:     "parent",
		v1.Role_ROLE_CHILD:      "child",
		v1.Role_ROLE_JUMP:       "jump",
		v1.Role_ROLE_REF:        "ref",
		v1.Role_ROLE_ATTACHMENT: "attachment",
	} {
		answer, err := f.client.CreateNote(t.Context(), connect.NewRequest(&v1.CreateNoteRequest{
			Title: "A " + word, Links: []*v1.Link{{To: "Ontology.md", Role: role}},
		}))
		if err != nil {
			t.Fatal(err)
		}
		if made := fileAt(t, f.root, answer.Msg.GetPath()); !strings.Contains(made, "role: "+word) {
			t.Errorf("the link does not carry the %s role:\n%s", word, made)
		}
	}
}
