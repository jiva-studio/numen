package plugins

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const vaultToolsPlugin = "agents-tools-vault"

type arguments = map[string]any

func TestNoteWriteReachesTheDisk(t *testing.T) {
	c, a := startAgent(t, vaultToolsPlugin, map[string]string{"Beds.md": "---\ntags: [garden]\n---\nOld prose.\n"})

	a.callTool(t, "note_write", arguments{"path": "Beds.md", "text": "Water the beds at dawn.\n"}, &struct{}{})

	want := "---\ntags: [garden]\n---\nWater the beds at dawn.\n"
	if got := readNote(t, c, "Beds.md"); got != want {
		t.Errorf("the file holds %q, want %q", got, want)
	}
	var note struct {
		Text string `json:"text"`
	}
	a.callTool(t, "note_read", arguments{"path": "Beds.md"}, &note)
	if note.Text != "Water the beds at dawn.\n" {
		t.Errorf("note_read returned the text %q", note.Text)
	}
}

func TestNoteRenameRepairsLinks(t *testing.T) {
	c, a := startAgent(t, vaultToolsPlugin, map[string]string{
		"Beds.md":     "Rows of beans.\n",
		"Calendar.md": "In May, see [[Beds]].\n",
	})

	var renamed struct {
		Path string `json:"path"`
		Move struct {
			RepairedNotes []string `json:"repairedNotes"`
		} `json:"move"`
	}
	a.callTool(t, "note_rename", arguments{"path": "Beds.md", "title": "Raised beds"}, &renamed)

	if renamed.Path != "Raised beds.md" || !slices.Equal(renamed.Move.RepairedNotes, []string{"Calendar.md"}) {
		t.Errorf("note_rename returned %+v", renamed)
	}
	if got := readNote(t, c, "Raised beds.md"); got != "Rows of beans.\n" {
		t.Errorf("the renamed note holds %q", got)
	}
	if got, want := readNote(t, c, "Calendar.md"), "In May, see [[Raised beds]].\n"; got != want {
		t.Errorf("the note with the link holds %q, want %q", got, want)
	}
}

func TestNoteMoveRejects51Notes(t *testing.T) {
	notes := map[string]string{}
	var paths []string
	for number := range 51 {
		path := fmt.Sprintf("Seed %02d.md", number)
		notes[path] = "A seed.\n"
		paths = append(paths, path)
	}
	c, a := startAgent(t, vaultToolsPlugin, notes)

	message := a.callToolForError(t, "note_move", arguments{"paths": paths, "folder": "Seeds"})

	if !strings.Contains(message, "at most 50") {
		t.Errorf("note_move returned the error %q, want the limit of 50 notes", message)
	}
	for _, path := range paths {
		readNote(t, c, path)
	}
}

func TestVaultAddListOpen(t *testing.T) {
	c, a := startAgent(t, vaultToolsPlugin, nil)
	folder := createVault(t, "orchard", map[string]string{"Pears.md": "Prune in winter.\n"})

	var added struct {
		ID string `json:"id"`
	}
	a.callTool(t, "vault_add", arguments{"path": folder, "name": "orchard"}, &added)

	var list struct {
		Vaults []struct {
			ID        string `json:"id"`
			Name      string `json:"name"`
			Path      string `json:"path"`
			IsCurrent bool   `json:"isCurrent"`
		} `json:"vaults"`
	}
	a.callTool(t, "vault_list", arguments{}, &list)
	if len(list.Vaults) != 2 {
		t.Fatalf("vault_list returned %+v, want the two vaults", list.Vaults)
	}
	for _, vault := range list.Vaults {
		if isAdded := vault.ID == added.ID; isAdded != (vault.Name == "orchard") || isAdded == vault.IsCurrent {
			t.Errorf("vault_list returned %+v, with orchard added as %s", vault, added.ID)
		}
	}

	a.callTool(t, "vault_open", arguments{"vault": "orchard"}, &struct{}{})

	if state := c.getVaultState(t); state.ID != added.ID {
		t.Errorf("the core shows the vault %s at %s, want %s", state.ID, state.Path, added.ID)
	}
}

func readNote(t *testing.T, c *core, path string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(c.vault, path))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func (c *core) writeFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(c.vault, path), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}
