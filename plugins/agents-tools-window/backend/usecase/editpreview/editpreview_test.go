package editpreview_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/agents-tools-window/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/agents-tools-window/backend/usecase/editpreview"
)

const (
	heronPath = "notes/Heron.md"
	heronNote = "---\ntitle: Gray Heron\n---\nHerons fish at dusk.\nThey wade.\n"
)

func serveFiles(files testsupport.Files) editpreview.Files {
	return func(domain.VaultID) editpreview.Vault { return files }
}

func createPreview(t *testing.T, files editpreview.Files, request editpreview.Request) editpreview.Preview {
	t.Helper()
	preview, err := editpreview.NewCreator(files).Create(t.Context(), request)
	if err != nil {
		t.Fatal(err)
	}
	if preview.Path != request.Path {
		t.Errorf("the preview names the path %q, want %q", preview.Path, request.Path)
	}
	return preview
}

func requireChanges(t *testing.T, preview editpreview.Preview, additions, deletions int) {
	t.Helper()
	if preview.Additions != additions || preview.Deletions != deletions {
		t.Errorf("the preview has +%d -%d, want +%d -%d: %s", preview.Additions, preview.Deletions, additions, deletions, preview.Diff)
	}
}

func TestThePreviewComparesWithTheProseOfTheNote(t *testing.T) {
	files := serveFiles(testsupport.Files{Texts: map[string]string{heronPath: heronNote}})

	preview := createPreview(t, files, editpreview.Request{Path: heronPath, ProposedText: "Herons fish at dawn.\nThey wade.\nThey fly.\n"})

	requireChanges(t, preview, 2, 1)
	for _, line := range []string{"-Herons fish at dusk.", "+Herons fish at dawn.", "+They fly."} {
		if !strings.Contains(preview.Diff, line) {
			t.Errorf("the diff has no line %q: %s", line, preview.Diff)
		}
	}
	if strings.Contains(preview.Diff, "title: Gray Heron") {
		t.Errorf("the diff has the frontmatter of the note: %s", preview.Diff)
	}
}

func TestThePreviewComparesWithTheOriginalTextOfTheRequest(t *testing.T) {
	files := serveFiles(testsupport.Files{Texts: map[string]string{heronPath: heronNote}})

	preview := createPreview(t, files, editpreview.Request{Path: heronPath, OriginalText: "Egrets wade.\n", ProposedText: "Egrets wade.\nEgrets fly.\n"})

	requireChanges(t, preview, 1, 0)
	if !strings.Contains(preview.Diff, "+Egrets fly.") || strings.Contains(preview.Diff, "dusk") {
		t.Errorf("the diff is not against the original text: %s", preview.Diff)
	}
}

func TestThePreviewKeepsTheDiffOfTheRequest(t *testing.T) {
	diff := "--- a/notes/Heron.md\n+++ b/notes/Heron.md\n@@ -1 +1 @@\n-old\n+new\n"

	preview := createPreview(t, nil, editpreview.Request{Path: heronPath, Diff: diff})

	requireChanges(t, preview, 1, 1)
	if preview.Diff != diff {
		t.Errorf("the diff is %q, want %q", preview.Diff, diff)
	}
}

func TestThePreviewOfANoteThatIsNotThereAddsEveryLine(t *testing.T) {
	for name, files := range map[string]editpreview.Files{
		"no note at the path":     serveFiles(testsupport.Files{}),
		"the host offers no file": nil,
		"no reader of the vault":  func(domain.VaultID) editpreview.Vault { return nil },
	} {
		t.Run(name, func(t *testing.T) {
			preview := createPreview(t, files, editpreview.Request{Path: "notes/Lapwing.md", ProposedText: "Lapwings call.\n"})

			requireChanges(t, preview, 1, 0)
		})
	}
}

func TestThePreviewReadsTheVaultOfTheRequest(t *testing.T) {
	vaults := map[domain.VaultID]string{"": "Plovers nest on the marsh.\n", "dune": "Plovers nest on the dune.\n"}
	files := func(vault domain.VaultID) editpreview.Vault {
		return testsupport.Files{Texts: map[string]string{"notes/Plover.md": vaults[vault]}}
	}
	for vault, text := range vaults {
		preview := createPreview(t, files, editpreview.Request{Vault: vault, Path: "notes/Plover.md", ProposedText: "Plovers nest on the beach.\n"})

		if !strings.Contains(preview.Diff, "-"+text) {
			t.Errorf("the diff in the vault %q does not remove %q: %s", vault, text, preview.Diff)
		}
	}
}

func TestThePreviewReportsAnErrorOfTheHost(t *testing.T) {
	unknown := errors.New("no vault of this id")

	_, err := editpreview.NewCreator(serveFiles(testsupport.Files{Err: unknown})).Create(t.Context(), editpreview.Request{Path: heronPath, ProposedText: "Herons fly."})

	if !errors.Is(err, unknown) || !strings.Contains(err.Error(), heronPath) {
		t.Errorf("Create returned the error %v, want %q with the path", err, unknown)
	}
}

func TestThePreviewRequiresAPathAndAnEdit(t *testing.T) {
	for want, request := range map[string]editpreview.Request{
		"path is required":                        {ProposedText: "Herons fly."},
		"either proposedText or diff is required": {Path: heronPath},
	} {
		_, err := editpreview.NewCreator(nil).Create(t.Context(), request)

		if err == nil || err.Error() != want {
			t.Errorf("Create returned the error %v, want %q", err, want)
		}
	}
}
