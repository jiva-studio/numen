package notes_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/usecase/notes"
)

const (
	heatFrontmatter = "---\ntitle: Heat Flow\n---\n"
	heatNote        = heatFrontmatter + "# Heat\nHeat flows from hot to cold.\n"
)

func newNotes(vault *testsupport.Vault) *notes.UseCase {
	return notes.New(vault, vault, vault, &stubResolver{})
}

func TestReadReturnsALongNoteInPartsThatJoinToItsProse(t *testing.T) {
	prose := strings.Repeat("Ödland und Moor, Heide und Sand.\n", 1200)
	u := newNotes(testsupport.NewVault(map[string]string{"Moor.md": heatFrontmatter + prose}))

	var joined strings.Builder
	for offset, parts := 0, 0; ; parts++ {
		part, err := u.Read(t.Context(), "Moor.md", offset, 0)
		if err != nil {
			t.Fatal(err)
		}
		if part.Offset != offset || part.Total != len(prose) || len(part.Text) > 16000 || len(part.Text) == 0 {
			t.Fatalf("part %d is %d bytes from %d of %d, want 1 to 16000 from %d of %d",
				parts, len(part.Text), part.Offset, part.Total, offset, len(prose))
		}
		joined.WriteString(part.Text)
		if part.NextOffset == 0 {
			break
		}
		if len(part.Text) < 16000-utf8.UTFMax {
			t.Fatalf("part %d is %d bytes and not the last, want about 16000", parts, len(part.Text))
		}
		offset = part.NextOffset
	}
	if joined.String() != prose {
		t.Errorf("the parts join to %d bytes, want the %d bytes of the prose", joined.Len(), len(prose))
	}
}

func TestReadOfAPartStartsAndEndsOnACharacter(t *testing.T) {
	const prose = "Öl und Ödland"
	u := newNotes(testsupport.NewVault(map[string]string{"Moor.md": prose}))
	for _, c := range []struct {
		offset, length int
		text           string
		start, next    int
	}{
		{1, 7, "l und ", 2, 8},
		{0, 1, "Ö", 0, 2},
		{-3, 2, "Ö", 0, 2},
		{8, 99, "Ödland", 8, 0},
		{8, 16001, "Ödland", 8, 0},
		{99, 5, "", len(prose), 0},
	} {
		part, err := u.Read(t.Context(), "Moor.md", c.offset, c.length)
		if err != nil {
			t.Fatal(err)
		}
		if part.Text != c.text || part.Offset != c.start || part.NextOffset != c.next || part.Total != len(prose) {
			t.Errorf("Read(%d, %d) gave %+v, want %q from %d and next %d", c.offset, c.length, part, c.text, c.start, c.next)
		}
	}
}

func TestAWriteKeepsTheFrontmatter(t *testing.T) {
	vault := testsupport.NewVault(map[string]string{"Heat.md": heatNote})
	text := "# Heat\nHeat spreads.\n"

	if _, err := newNotes(vault).Write(t.Context(), "Heat.md", &text, ""); err != nil {
		t.Fatal(err)
	}

	if got, want := vault.Notes["Heat.md"], heatFrontmatter+text; got != want {
		t.Errorf("Heat.md contains %q, want %q", got, want)
	}
}

func TestAWriteOfAFrontmatterBlockIsRejected(t *testing.T) {
	vault := testsupport.NewVault(map[string]string{"Heat.md": heatNote})
	text := "---\ntitle: Warmth\n---\nHeat.\n"

	_, err := newNotes(vault).Write(t.Context(), "Heat.md", &text, "")

	if err == nil || !strings.Contains(err.Error(), "frontmatter") || vault.Notes["Heat.md"] != heatNote {
		t.Errorf("Write gave the error %v and left %q, want the block rejected and the note unchanged", err, vault.Notes["Heat.md"])
	}
}

func TestEditReplacesTheOnePlaceOfTheOldText(t *testing.T) {
	for _, c := range []struct{ oldText, newText, prose string }{
		{"hot to cold", "warm to cool", "# Heat\nHeat flows from warm to cool.\n"},
		{"# Heat", "# Warmth", "# Warmth\nHeat flows from hot to cold.\n"},
		{"cold.\n", "cold.\nAlways.\n", "# Heat\nHeat flows from hot to cold.\nAlways.\n"},
	} {
		vault := testsupport.NewVault(map[string]string{"Heat.md": heatNote})

		got, err := newNotes(vault).Edit(t.Context(), "Heat.md", c.oldText, c.newText)
		if err != nil {
			t.Fatal(err)
		}

		want := heatFrontmatter + c.prose
		if vault.Notes["Heat.md"] != want || got.Fingerprint != domain.HashContent([]byte(want)) || got.Bytes != len(want) {
			t.Errorf("Edit of %q gave %+v and wrote %q, want %q", c.oldText, got, vault.Notes["Heat.md"], want)
		}
		if len(vault.Scanned) != 1 {
			t.Errorf("Edit of %q updated the index for %v, want Heat.md once", c.oldText, vault.Scanned)
		}
	}
}

func TestEditRejectsAChangeItCannotMakeAndKeepsTheNote(t *testing.T) {
	const note = "---\ntitle: Banana\n---\nA banana boat. A boat.\n"
	for name, c := range map[string]struct{ path, oldText, newText, want string }{
		"no path":                     {" ", "boat", "ship", "path is required"},
		"no old text":                 {"Boat.md", "", "ship", "oldText is required"},
		"a text of the frontmatter":   {"Boat.md", "title", "name", "0 times"},
		"two places":                  {"Boat.md", "boat", "ship", "2 times"},
		"two places that overlap":     {"Boat.md", "ana", "ini", "2 times"},
		"a prose that begins a block": {"Boat.md", "A banana boat. A boat.", "---\ntitle: Ship\n---", "frontmatter"},
		"a note that is not there":    {"Ship.md", "boat", "ship", "Ship.md does not exist"},
	} {
		t.Run(name, func(t *testing.T) {
			vault := testsupport.NewVault(map[string]string{"Boat.md": note})

			_, err := newNotes(vault).Edit(t.Context(), c.path, c.oldText, c.newText)

			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("Edit gave the error %v, want %q in it", err, c.want)
			}
			if vault.Notes["Boat.md"] != note || len(vault.Notes) != 1 {
				t.Errorf("the vault has %q, want Boat.md unchanged", vault.Notes)
			}
		})
	}
}

// changingVault is a vault in which another program changes each note right after it is read.
type changingVault struct {
	*testsupport.Vault
}

func (c changingVault) Read(ctx context.Context, path string) ([]byte, domain.FileStat, error) {
	content, stat, err := c.Vault.Read(ctx, path)
	c.Notes[path] = string(content) + "Changed.\n"
	return content, stat, err
}

func TestEditOfANoteThatChangesDuringTheEditKeepsTheChange(t *testing.T) {
	vault := testsupport.NewVault(map[string]string{"Heat.md": heatNote})

	_, err := notes.New(changingVault{vault}, vault, vault, &stubResolver{}).Edit(t.Context(), "Heat.md", "hot to cold", "warm to cool")

	if !errors.Is(err, host.ErrStale) || !strings.Contains(err.Error(), "Heat.md changed while it was written") {
		t.Errorf("Edit gave the error %v, want Heat.md named as changed", err)
	}
	if got := vault.Notes["Heat.md"]; got != heatNote+"Changed.\n" {
		t.Errorf("Heat.md contains %q, want the change of the other program", got)
	}
}
