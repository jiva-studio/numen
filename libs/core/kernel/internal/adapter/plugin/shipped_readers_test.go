package plugin_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	catalogmanifest "github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifestjson"
)

// readShippedManifests reads the manifests of every plugin the repository ships.
func readShippedManifests(t *testing.T) []catalogmanifest.Manifest {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join("..", "..", "..", "..", "..", "..", "plugins", "*", "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) == 0 {
		t.Fatal("no manifest found under the plugins")
	}
	var out []catalogmanifest.Manifest
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		parsed, err := manifestjson.Read(strings.NewReader(string(raw)))
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		out = append(out, parsed)
	}
	return out
}

func TestTheShippedPluginsOpenTextAndMarkdownFilesInTheTextEditor(t *testing.T) {
	host := newReaderHost(readShippedManifests(t)...)

	readers := getReaders(host.Management)

	text := readers["md.numen.editors.text"]
	if len(text) != 1 || text[0].ID != "text" {
		t.Fatalf("the Text Editor declares the readers %+v, want the one reader text", text)
	}
	for _, extension := range []string{"txt", "md"} {
		if !slices.Contains(text[0].Extensions, extension) {
			t.Errorf("the Text Editor opens %v, want %s among them", text[0].Extensions, extension)
		}
	}
	for id, declared := range readers {
		if id == "md.numen.editors.text" {
			continue
		}
		for _, reader := range declared {
			if slices.Contains(reader.Extensions, "txt") || slices.Contains(reader.Extensions, "md") {
				t.Errorf("the plugin %s opens %v in its reader %s, want txt and md in the Text Editor only", id, reader.Extensions, reader.ID)
			}
		}
	}
}

func TestNotesDeclaresNoReader(t *testing.T) {
	host := newReaderHost(readShippedManifests(t)...)

	if declared := getReaders(host.Management)["md.numen.notes"]; len(declared) != 0 {
		t.Errorf("Notes declares the readers %+v, want none: it opens only notes", declared)
	}
}
