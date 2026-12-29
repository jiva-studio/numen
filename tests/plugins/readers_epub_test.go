package plugins

import (
	"archive/zip"
	"bytes"
	"io"
	"net/http"
	"testing"
)

const (
	epubReaderPlugin = "readers-epub"
	bedPlan          = `<svg xmlns="http://www.w3.org/2000/svg" width="30" height="20"><rect width="30" height="20"/></svg>`
)

func TestPictureOfABookIsServed(t *testing.T) {
	c := startCore(t, map[string]string{"Garden.epub": createBook(t, "The plan of the beds.")}, map[string]map[string]any{epubReaderPlugin: nil})

	address := "http://numen/plugin/md.numen.readers.epub/entries/OEBPS/plan.svg?path=Garden.epub"
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, address, nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := c.client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	picture, err := io.ReadAll(response.Body)
	if err := response.Body.Close(); err != nil {
		t.Error(err)
	}
	if err != nil {
		t.Fatal(err)
	}

	mediaType := response.Header.Get("Content-Type")
	if response.StatusCode != http.StatusOK || mediaType != "image/svg+xml" || string(picture) != bedPlan {
		t.Errorf("the answer is %s, %q, %q, want the picture %q", response.Status, mediaType, picture, bedPlan)
	}
}

func createBook(t *testing.T, words string) string {
	t.Helper()
	var book bytes.Buffer
	archive := zip.NewWriter(&book)
	for _, entry := range []struct{ name, text string }{
		{"mimetype", "application/epub+zip"},
		{"META-INF/container.xml", `<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container"><rootfiles>` +
			`<rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles></container>`},
		{"OEBPS/content.opf", `<package version="3.0" xmlns="http://www.idpf.org/2007/opf"><metadata xmlns:dc="http://purl.org/dc/elements/1.1/">` +
			`<dc:title>Garden</dc:title></metadata><manifest><item id="beds" href="beds.xhtml" media-type="application/xhtml+xml"/>` +
			`<item id="plan" href="plan.svg" media-type="image/svg+xml"/></manifest><spine><itemref idref="beds"/></spine></package>`},
		{"OEBPS/beds.xhtml", `<html xmlns="http://www.w3.org/1999/xhtml"><body><p>` + words + `</p><img src="plan.svg" alt="Plan"/></body></html>`},
		{"OEBPS/plan.svg", bedPlan},
	} {
		file, err := archive.CreateHeader(&zip.FileHeader{Name: entry.name, Method: zip.Store})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(file, entry.text); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	return book.String()
}
