package transcription

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/domain/recording"
)

type formatsManifest struct {
	Description string `json:"description"`
	Contributes struct {
		Handlers []struct {
			Command string `json:"command"`
			When    string `json:"when"`
		} `json:"handlers"`
	} `json:"contributes"`
}

func readFormatsManifest(t *testing.T) formatsManifest {
	t.Helper()
	var manifest formatsManifest
	if err := json.Unmarshal(Manifest, &manifest); err != nil {
		t.Fatal(err)
	}
	return manifest
}

func readEnglishTexts(t *testing.T) map[string]string {
	t.Helper()
	content, err := os.ReadFile("locales/en.json")
	if err != nil {
		t.Fatal(err)
	}
	var texts map[string]string
	if err := json.Unmarshal(content, &texts); err != nil {
		t.Fatal(err)
	}
	return texts
}

// Transcribe is offered on a file of exactly the types the decoder reads.
func TestManifestOffersTranscribeOnTheTypesTheDecoderReads(t *testing.T) {
	manifest := readFormatsManifest(t)
	quoted := make([]string, 0, len(listContentTypes()))
	for _, contentType := range listContentTypes() {
		quoted = append(quoted, "'"+contentType+"'")
	}
	want := "target.contentType in [" + strings.Join(quoted, ", ") + "]"
	var whens []string
	for _, handler := range manifest.Contributes.Handlers {
		if handler.Command == "app:file.createText" {
			whens = append(whens, handler.When)
		}
	}
	if !slices.Equal(whens, []string{want}) {
		t.Errorf("the handlers of app:file.createText hold when %q, want one with %q", whens, want)
	}
}

func TestManifestDescriptionNamesTheFormatsTheDecoderReads(t *testing.T) {
	description := readEnglishTexts(t)[readFormatsManifest(t).Description]
	for _, format := range recording.ListFormats() {
		if !strings.Contains(description, format.Name) {
			t.Errorf("the description %q does not name %s", description, format.Name)
		}
	}
}

func listContentTypes() []string {
	var types []string
	for _, format := range recording.ListFormats() {
		types = append(types, format.ContentType)
	}
	return types
}
