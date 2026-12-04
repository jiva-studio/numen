package note_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// savingAfterRead is a vault in which another program saves one note right
// after the first time the application reads it.
type savingAfterRead struct {
	t     *testing.T
	path  string
	saved string
	done  *bool
}

func (s savingAfterRead) Open(v domain.Vault) (vaultport.VaultReader, error) {
	reader, err := vaultreader.Readers{}.Open(v)
	if err != nil {
		return nil, err
	}
	return savingReader{VaultReader: reader, of: s, root: v.Path}, nil
}

type savingReader struct {
	vaultport.VaultReader
	of   savingAfterRead
	root string
}

func (r savingReader) Read(ctx context.Context, path string) ([]byte, error) {
	raw, err := r.VaultReader.Read(ctx, path)
	if err != nil || path != r.of.path || *r.of.done {
		return raw, err
	}
	*r.of.done = true
	if err := os.WriteFile(filepath.Join(r.root, filepath.FromSlash(path)), []byte(r.of.saved), 0o644); err != nil {
		r.of.t.Fatal(err)
	}
	return raw, nil
}

func TestLinkRepairKeepsAnExternalSaveMadeAfterReadingTheNote(t *testing.T) {
	c := openLinkedVault(t)
	saved := heatLinkedToEntropy + "Heat flows from a hot body to a cold one.\n"
	readers := savingAfterRead{t: t, path: "physics/Heat.md", saved: saved, done: new(bool)}

	res, err := c.moveOf(moveParts{readers: readers}).Execute(
		t.Context(), c.vault, "physics/Entropy.md", "archive/Thermodynamics.md")
	if err != nil {
		t.Fatal(err)
	}
	if !*readers.done {
		t.Fatal("the repair never read physics/Heat.md")
	}
	body := c.read(t, "physics/Heat.md")
	if !strings.Contains(body, "Heat flows from a hot body to a cold one.") {
		t.Errorf("the repair wrote over the text another program saved after the note was read:\n%s", body)
	}
	if strings.Contains(body, "physics/Entropy.md") {
		t.Errorf("the link is not repaired in the saved text:\n%s", body)
	}
	if !slices.Equal(res.Repaired, []string{"physics/Heat.md"}) {
		t.Errorf("the notes written again are %v", res.Repaired)
	}
}
