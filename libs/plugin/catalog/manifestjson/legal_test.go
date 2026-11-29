package manifestjson_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifestjson"
)

const legalManifest = `{"id":"a.b","name":"A","version":"1.0.0",%s}`

func readLegal(t *testing.T, fields string) (manifest.Manifest, error) {
	t.Helper()
	return manifestjson.Read(strings.NewReader(strings.Replace(legalManifest, "%s", fields, 1)))
}

func TestManifestReadsItsLegalDocumentsInOrder(t *testing.T) {
	m, err := readLegal(t, `"legal":[{"id":"terms","title":"Terms","url":"https://numen.md/sync/terms"},{"id":"data-privacy","title":"Privacy","url":"https://numen.md/sync/privacy"}]`)
	if err != nil {
		t.Fatal(err)
	}

	want := []manifest.LegalDocument{
		{ID: "terms", Title: "Terms", URL: "https://numen.md/sync/terms"},
		{ID: "data-privacy", Title: "Privacy", URL: "https://numen.md/sync/privacy"},
	}
	if len(m.Legal) != len(want) || m.Legal[0] != want[0] || m.Legal[1] != want[1] {
		t.Errorf("Legal = %+v, want %+v", m.Legal, want)
	}
}

func TestManifestWithoutLegalDocumentsHasNone(t *testing.T) {
	m, err := readLegal(t, `"description":"d"`)
	if err != nil {
		t.Fatal(err)
	}

	if len(m.Legal) != 0 {
		t.Errorf("Legal = %+v, want none", m.Legal)
	}
}

func TestManifestRejectsALegalDocumentDeclaredWrongly(t *testing.T) {
	tests := map[string]string{
		"no id":              `"legal":[{"title":"Terms","url":"https://numen.md/sync/terms"}]`,
		"uppercase id":       `"legal":[{"id":"Terms","title":"Terms","url":"https://numen.md/sync/terms"}]`,
		"underscore id":      `"legal":[{"id":"my_terms","title":"Terms","url":"https://numen.md/sync/terms"}]`,
		"twice":              `"legal":[{"id":"terms","title":"Terms","url":"https://numen.md/a"},{"id":"terms","title":"Again","url":"https://numen.md/b"}]`,
		"no title":           `"legal":[{"id":"terms","url":"https://numen.md/sync/terms"}]`,
		"space in the title": `"legal":[{"id":"terms","title":" Terms","url":"https://numen.md/sync/terms"}]`,
		"no url":             `"legal":[{"id":"terms","title":"Terms"}]`,
		"http url":           `"legal":[{"id":"terms","title":"Terms","url":"http://numen.md/sync/terms"}]`,
		"url with space":     `"legal":[{"id":"terms","title":"Terms","url":"https://numen.md/sync/ terms"}]`,
		"relative url":       `"legal":[{"id":"terms","title":"Terms","url":"/sync/terms"}]`,
	}
	for name, fields := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := readLegal(t, fields); !errors.Is(err, manifest.ErrInvalidLegalDocument) {
				t.Errorf("err = %v, want ErrInvalidLegalDocument", err)
			}
		})
	}
}
