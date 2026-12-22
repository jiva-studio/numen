package service_test

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/service"
)

// noteAnswer is the answer of note_read with the tool's JSON keys.
type noteAnswer struct {
	Path        string `json:"path"`
	Text        string `json:"text"`
	Offset      int    `json:"offset"`
	Total       int    `json:"total"`
	NextOffset  int    `json:"nextOffset"`
	Fingerprint string `json:"fingerprint"`
}

// writtenAnswer is the answer of note_create, note_write and note_edit with the tools' JSON keys.
type writtenAnswer struct {
	Path        string `json:"path"`
	Fingerprint string `json:"fingerprint"`
}

func newNoteRegistry(t *testing.T) *tools.Registry {
	t.Helper()
	_, svc := setupTestVault()
	registry, err := svc.BuildRegistry()
	if err != nil {
		t.Fatal(err)
	}
	return registry
}

func readNote(t *testing.T, registry *tools.Registry, arguments string) noteAnswer {
	t.Helper()
	var out noteAnswer
	decodeInto(t, callTool(t, registry, testVault, "note_read", arguments), &out)
	return out
}

func TestNoteReadReturnsALongNoteInPartsThatJoinToItsProse(t *testing.T) {
	v, svc := setupTestVault()
	prose := strings.Repeat("Ödland und Moor, Heide und Sand.\n", 1200)
	v.WriteFile("Moor.md", "---\ntitle: Moor\n---\n"+prose)
	registry, err := svc.BuildRegistry()
	if err != nil {
		t.Fatal(err)
	}

	var joined strings.Builder
	offset, parts := 0, 0
	for {
		part := readNote(t, registry, `{"path":"Moor.md","offset":`+strconv.Itoa(offset)+`}`)
		parts++
		if part.Total != len(prose) || part.Offset != offset || len(part.Text) > 16000 {
			t.Fatalf("part %d is %d bytes from %d of %d, want at most 16000 from %d of %d", parts, len(part.Text), part.Offset, part.Total, offset, len(prose))
		}
		joined.WriteString(part.Text)
		if part.NextOffset == 0 {
			break
		}
		offset = part.NextOffset
	}
	if joined.String() != prose || parts < 3 {
		t.Errorf("%d parts joined to %d bytes, want the %d bytes of the prose in 3 parts or more", parts, joined.Len(), len(prose))
	}
}

func TestNoteReadOfAPartStartsAndEndsOnACharacter(t *testing.T) {
	v, svc := setupTestVault()
	v.WriteFile("Moor.md", "Öl und Ödland")
	registry, err := svc.BuildRegistry()
	if err != nil {
		t.Fatal(err)
	}

	part := readNote(t, registry, `{"path":"Moor.md","offset":1,"length":7}`)
	if part.Text != "l und " || part.Offset != 2 || part.NextOffset != 8 || part.Total != len("Öl und Ödland") {
		t.Errorf("note_read from the middle of Ö gave %+v, want l und from 2 to the next part at 8", part)
	}
}

func TestNoteReadOfAShortNoteReturnsItWholeWithoutANextOffset(t *testing.T) {
	registry := newNoteRegistry(t)
	answer := decodeAnswer(t, callTool(t, registry, testVault, "note_read", `{"path":"Heat.md"}`))
	prose := "# Heat\nHeat flows from hot to cold.\nReferences [[Entropy]]."
	if answer["text"] != prose || answer["total"] != float64(len(prose)) || answer["offset"] != float64(0) {
		t.Errorf("note_read gave %v, want the whole prose of %d bytes from 0", answer, len(prose))
	}
	if next, isThere := answer["nextOffset"]; isThere {
		t.Errorf("note_read of a whole note gave the nextOffset %v", next)
	}
}

func TestNoteEditReplacesTheOnePlaceTheOldTextOccurs(t *testing.T) {
	v, svc := setupTestVault()
	registry, err := svc.BuildRegistry()
	if err != nil {
		t.Fatal(err)
	}
	var out writtenAnswer
	decodeInto(t, callTool(t, registry, testVault, "note_edit",
		`{"path":"Heat.md","oldText":"hot to cold","newText":"a warm body to a cool one"}`), &out)

	requireContent(t, v, "Heat.md", "# Heat\nHeat flows from a warm body to a cool one.\nReferences [[Entropy]].")
	if again := readNote(t, registry, `{"path":"Heat.md"}`); out.Path != "Heat.md" || out.Fingerprint != again.Fingerprint {
		t.Errorf("note_edit answered %+v, want Heat.md with the fingerprint note_read now gives, %s", out, again.Fingerprint)
	}
}

func TestNoteEditRejectsAnOldTextThatDoesNotOccurOnceAndNamesTheCount(t *testing.T) {
	v, svc := setupTestVault()
	registry, err := svc.BuildRegistry()
	if err != nil {
		t.Fatal(err)
	}
	before, _ := v.ReadContent("Entropy.md")
	for oldText, count := range map[string]string{"Entropy": "3 times", "Neutrino": "0 times"} {
		rejection := getRejectionText(t, registry, testVault, "note_edit",
			`{"path":"Entropy.md","oldText":"`+oldText+`","newText":"Disorder"}`)
		if !strings.Contains(rejection, count) {
			t.Errorf("note_edit of %s gave the error %q, want %q named", oldText, rejection, count)
		}
	}
	requireContent(t, v, "Entropy.md", before)
}

// changedOnReadVault is the physics vault in which another program changes the note at changed right
// after a tool reads it, before the tool writes it.
type changedOnReadVault struct {
	*hosttest.Vault
	changed string
}

func (c changedOnReadVault) Read(ctx context.Context, filePath string) ([]byte, domain.FileStat, error) {
	content, stat, err := c.Vault.Read(ctx, filePath)
	if err == nil && filePath == c.changed {
		c.WriteFile(filePath, string(content)+otherProgramLine)
	}
	return content, stat, err
}

func TestNoteEditOfANoteChangedDuringTheEditIsRejectedAndKeepsTheChange(t *testing.T) {
	v, _ := setupTestVault()
	changing := changedOnReadVault{Vault: v, changed: "Heat.md"}
	registry, err := service.New(func(id domain.VaultID) service.Vault {
		on := v.With(id)
		return service.Vault{Files: changing, Writer: on, Index: on, Notes: on, Links: on, Arranger: on, RelatedNotes: on, Problems: on, Editor: on, Selector: on}
	}).BuildRegistry()
	if err != nil {
		t.Fatal(err)
	}

	rejection := getRejectionText(t, registry, testVault, "note_edit", `{"path":"Heat.md","oldText":"hot to cold","newText":"warm to cool"}`)
	if !strings.Contains(rejection, "Heat.md changed while it was written") {
		t.Errorf("note_edit of a note changed during the edit gave the error %q, want Heat.md named as changed", rejection)
	}
	requireContent(t, v, "Heat.md", "# Heat\nHeat flows from hot to cold.\nReferences [[Entropy]]."+otherProgramLine)
}

func TestTheInputOfNoteEditHasNoFingerprintAndTheInputOfNoteWriteHasOne(t *testing.T) {
	registry := newNoteRegistry(t)
	requireKeys(t, "the input schema of note_edit", getSchemaProperties(t, getToolSchema(t, registry, "note_edit", false)),
		[]string{"path", "oldText", "newText"}, []string{"fingerprint"})
	requireKeys(t, "the input schema of note_write", getSchemaProperties(t, getToolSchema(t, registry, "note_write", false)),
		[]string{"path", "text", "fingerprint"}, nil)
}

func TestNoteWriteDoesNotCreateANoteAndNamesNoteCreate(t *testing.T) {
	v, svc := setupTestVault()
	registry, err := svc.BuildRegistry()
	if err != nil {
		t.Fatal(err)
	}
	rejection := getRejectionText(t, registry, testVault, "note_write", `{"path":"Gravity.md","text":"Gravity attracts."}`)
	if !strings.Contains(rejection, "note_create") {
		t.Errorf("note_write of a missing note gave the error %q, want note_create named", rejection)
	}
	requireAbsent(t, v, "Gravity.md")
}

func TestNoteCreateCreatesTheNoteInTheFolderWithItsProse(t *testing.T) {
	v, svc := setupTestVault()
	registry, err := svc.BuildRegistry()
	if err != nil {
		t.Fatal(err)
	}

	var out writtenAnswer
	decodeInto(t, callTool(t, registry, testVault, "note_create",
		`{"title":"Gravity","folder":"Forces","text":"Gravity attracts."}`), &out)

	requireContent(t, v, "Forces/Gravity.md", "Gravity attracts.\n")
	if read := readNote(t, registry, `{"path":"Forces/Gravity.md"}`); out.Path != "Forces/Gravity.md" || out.Fingerprint != read.Fingerprint {
		t.Errorf("note_create answered %+v, want Forces/Gravity.md with the fingerprint %s", out, read.Fingerprint)
	}
	rejection := getRejectionText(t, registry, testVault, "note_create", `{"title":"Gravity","folder":"/Forces/","text":"Gravity repels."}`)
	if !strings.Contains(rejection, "Forces/Gravity.md") {
		t.Errorf("note_create of an existing note gave the error %q, want its path named", rejection)
	}
	requireContent(t, v, "Forces/Gravity.md", "Gravity attracts.\n")
}

func TestNoteCreateWithARelatedNoteCreatesTheLinkedNoteInItsFolder(t *testing.T) {
	v, svc := setupTestVault()
	v.WriteFile("Thermo/Carnot.md", "# Carnot\nAn ideal engine.\n")
	registry, err := svc.BuildRegistry()
	if err != nil {
		t.Fatal(err)
	}

	var out writtenAnswer
	decodeInto(t, callTool(t, registry, testVault, "note_create",
		`{"title":"Engines","text":"Engines turn heat into work.","related":"Thermo/Carnot.md","role":"parent"}`), &out)

	content, _ := v.ReadContent("Thermo/Engines.md")
	if out.Path != "Thermo/Engines.md" || !strings.Contains(content, "to: Carnot") || !strings.Contains(content, "role: child") ||
		!strings.HasSuffix(content, "---\nEngines turn heat into work.\n") {
		t.Errorf("note_create answered %+v and wrote %q, want Thermo/Engines.md with a child link to Carnot and its prose", out, content)
	}
}

func TestNoteCreateWithARelatedNoteAndAFolderMovesTheNoteThere(t *testing.T) {
	v, svc := setupTestVault()
	registry, err := svc.BuildRegistry()
	if err != nil {
		t.Fatal(err)
	}

	var out writtenAnswer
	decodeInto(t, callTool(t, registry, testVault, "note_create",
		`{"title":"Second law","folder":"Laws","text":"Entropy never decreases.","related":"Entropy","role":"child"}`), &out)

	content, _ := v.ReadContent("Laws/Second law.md")
	if out.Path != "Laws/Second law.md" || !strings.Contains(content, "to: Entropy") || !strings.Contains(content, "role: parent") ||
		!strings.Contains(content, "Entropy never decreases.") {
		t.Errorf("note_create answered %+v and wrote %q, want Laws/Second law.md with a parent link to Entropy", out, content)
	}
	requireAbsent(t, v, "Second law.md")
}

func TestNoteCreateRejectsARoleWithoutARelatedNoteAndARoleThatIsNoConnection(t *testing.T) {
	v, svc := setupTestVault()
	registry, err := svc.BuildRegistry()
	if err != nil {
		t.Fatal(err)
	}
	for arguments, want := range map[string]string{
		`{"title":"Radiation","role":"child"}`:                   "related",
		`{"title":"Radiation","related":"Heat.md","role":"ref"}`: "parent, child or jump",
		`{"title":"","text":"Heat travels as light."}`:           "title",
	} {
		if rejection := getRejectionText(t, registry, testVault, "note_create", arguments); !strings.Contains(rejection, want) {
			t.Errorf("note_create %s gave the error %q, want %q in it", arguments, rejection, want)
		}
	}
	requireAbsent(t, v, "Radiation.md")
}

func TestNoteEditCountsPlacesThatOverlap(t *testing.T) {
	v, svc := setupTestVault()
	v.WriteFile("Boat.md", "A banana boat.\n")
	registry, err := svc.BuildRegistry()
	if err != nil {
		t.Fatal(err)
	}
	rejection := getRejectionText(t, registry, testVault, "note_edit",
		`{"path":"Boat.md","oldText":"ana","newText":"ini"}`)
	if !strings.Contains(rejection, "2 times") {
		t.Errorf("note_edit of ana in banana gave the error %q, want 2 times named", rejection)
	}
	requireContent(t, v, "Boat.md", "A banana boat.\n")
}
