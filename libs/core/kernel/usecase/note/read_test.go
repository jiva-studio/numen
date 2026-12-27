package note_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/note"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"

	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
)

func openNoteRead(t *testing.T, notes map[string]string) (note.Read, domain.Vault) {
	t.Helper()
	return note.NewRead(vaultreader.Readers{}), vaulttest.NewVault(t, notes)
}

func read(t *testing.T, u note.Read, v domain.Vault, path string) edit.Contents {
	t.Helper()
	contents, err := u.Execute(t.Context(), v, path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return contents
}

func TestAReadProducesTheProseAndWhatTheFileWas(t *testing.T) {
	t.Parallel()
	raw := "---\nid: 01J8F3K2M9QRSTVWXYZ012\n---\n# Entropy\n\nA measure of disorder.\n"
	u, v := openNoteRead(t, map[string]string{"Entropy.md": raw})

	got := read(t, u, v, "Entropy.md")
	if got.Outcome != edit.Ok {
		t.Fatalf("want ok, got %q", got.Outcome)
	}
	if got.Body != "# Entropy\n\nA measure of disorder.\n" {
		t.Errorf("the frontmatter came back as prose: %q", got.Body)
	}
	if got.FileStat.Size != int64(len(raw)) || got.FileStat.Path != "Entropy.md" {
		t.Errorf("the file was not described: %+v", got.FileStat)
	}
}

// One database holds every vault and one folder is read at a time. A read is
// answered by the vault it was given and by no other.
func TestAReadStaysInTheVaultItWasGiven(t *testing.T) {
	t.Parallel()
	u, physics := openNoteRead(t, map[string]string{
		"Entropy.md":  "# Entropy\n\nA measure of disorder.\n",
		"Momentum.md": "# Momentum\n",
	})
	_, kitchen := openNoteRead(t, map[string]string{
		"Entropy.md": "# Saffron\n\nRice, butter, cardamom.\n",
	})

	fromPhysics := read(t, u, physics, "Entropy.md")
	if !strings.Contains(fromPhysics.Body, "disorder") || strings.Contains(fromPhysics.Body, "cardamom") {
		t.Errorf("the other vault answered: %q", fromPhysics.Body)
	}
	fromKitchen := read(t, u, kitchen, "Entropy.md")
	if !strings.Contains(fromKitchen.Body, "cardamom") || strings.Contains(fromKitchen.Body, "disorder") {
		t.Errorf("the other vault answered: %q", fromKitchen.Body)
	}
	if got := read(t, u, kitchen, "Momentum.md"); got.Outcome != edit.Missing {
		t.Errorf("a note of the other vault was found here: %+v", got)
	}
}

type unopenableReaders struct{ err error }

func (r unopenableReaders) Open(domain.Vault) (vaultport.VaultReader, error) { return nil, r.err }

func TestAVaultThatCannotBeOpenedIsAnError(t *testing.T) {
	t.Parallel()
	broken := errors.New("the vault is gone")

	got, err := note.NewRead(unopenableReaders{err: broken}).Execute(t.Context(), domain.Vault{}, "Entropy.md")
	if !errors.Is(err, broken) {
		t.Fatalf("want the vault's own error, got %v", err)
	}
	if got != (edit.Contents{}) {
		t.Errorf("an error came back with contents: %+v", got)
	}
}
