package manifestjson

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

const tideManifest = `{"id": "org.example.tides", "name": "Tides", "version": "1.0.0", "protocol": 1,
	"targets": ["desktop.notes", "mobile.notes"],
	"contributes": {"help": [
		{"id": "tables", "title": "Tide tables", "description": "Read a tide table.", "file": "help/tables.md"},
		{"id": "ports", "title": "Ports", "description": "Pick a port.", "file": "help/desktop/ports.md", "targets": ["desktop.notes"]},
		{"id": "broken", "title": "", "description": "No title.", "file": "help/broken.md"}
	]}}`

func writeHelpFolder(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestABadHelpTopicIsLeftOutAndThePluginIsRead(t *testing.T) {
	m, err := Decode([]byte(tideManifest))
	if err != nil {
		t.Fatal(err)
	}

	var ids []string
	for _, topic := range m.Contributes.Help {
		ids = append(ids, topic.ID)
	}
	if want := []string{"tables", "ports"}; !slices.Equal(ids, want) {
		t.Errorf("topics %q, want %q", ids, want)
	}
	if got := m.Contributes.Help[1].Targets; !slices.Equal(got, manifest.Targets{"desktop.notes"}) {
		t.Errorf("targets %q", got)
	}
	if len(m.Warnings) != 1 || !strings.Contains(m.Warnings[0], `"broken"`) {
		t.Errorf("warnings %q, want one that names the topic", m.Warnings)
	}
}

func TestValidationReportsABadTopicAndEachBadHelpFile(t *testing.T) {
	dir := writeHelpFolder(t, map[string]string{
		"help/tables.md": strings.Repeat("a", manifest.MaxHelpSize+1),
		"help/broken.md": "text",
	})

	issues, err := ListIssues([]byte(tideManifest), dir)
	if err != nil {
		t.Fatal(err)
	}

	all := strings.Join(issues, "\n")
	for _, want := range []string{`help topic "broken": the title is empty`, `help topic "tables": file "help/tables.md" is larger`, `help topic "ports"`} {
		if !strings.Contains(all, want) {
			t.Errorf("issues %q, want %q", issues, want)
		}
	}
	if len(issues) != 3 {
		t.Errorf("issues %q, want three", issues)
	}
}

func TestAHelpFileOfTheLargestSizeIsRead(t *testing.T) {
	text := strings.Repeat("a", manifest.MaxHelpSize)
	dir := writeHelpFolder(t, map[string]string{"help/tables.md": text})

	got, err := ReadHelpFile(dir, "help/tables.md")

	if err != nil || got != text {
		t.Errorf("read %d bytes and %v, want %d", len(got), err, len(text))
	}
}

func TestAHelpFileThatIsNoTextIsNotRead(t *testing.T) {
	dir := writeHelpFolder(t, map[string]string{"help/tables.md": "\xff\xfe"})

	if _, err := ReadHelpFile(dir, "help/tables.md"); err == nil {
		t.Error("read a file that is not UTF-8")
	}
}

func TestAHelpFileOfALinkedPluginIsReadFromItsFiles(t *testing.T) {
	files := fstest.MapFS{"help/tables.md": {Data: []byte("High water at noon.")}}

	got, err := ReadBuiltInHelpFile(files, "help/tables.md")

	if err != nil || got != "High water at noon." {
		t.Errorf("read %q and %v", got, err)
	}
	if _, err := ReadBuiltInHelpFile(files, "manifest.json"); err == nil {
		t.Error("read a file outside the help folder")
	}
}
