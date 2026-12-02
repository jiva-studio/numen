package navigation_test

import (
	"archive/zip"
	"bytes"
	"testing"

	"github.com/jiva-studio/numen/plugins/readers-epub/backend/epub/archive"
	"github.com/jiva-studio/numen/plugins/readers-epub/backend/epub/navigation"
	"github.com/jiva-studio/numen/plugins/readers-epub/backend/epub/opf"
	"github.com/jiva-studio/numen/plugins/readers-epub/backend/epub/text"
)

func indexFromEntries(t *testing.T, entries map[string][]byte) map[string]*zip.File {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range entries {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(content); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	return archive.CreateIndex(zr)
}

func newExtractorWithChapters() *text.Extractor {
	x := text.NewExtractor()
	x.ReadDocument("EPUB/c1.xhtml", []byte(`<html><body><h1 id="s1">One</h1><p>First</p></body></html>`))
	x.ReadDocument("EPUB/c2.xhtml", []byte(`<html><body><h1 id="s2">Two</h1><p>Second</p></body></html>`))
	return x
}

func TestReadPartsFromNCX(t *testing.T) {
	ncx := []byte(`<?xml version="1.0"?>
<ncx>
  <navMap>
    <navPoint id="p0">
      <navLabel><text>Group without content</text></navLabel>
      <navPoint id="p1">
        <navLabel><text>Chapter 1</text></navLabel>
        <content src="c1.xhtml#s1"/>
      </navPoint>
    </navPoint>
    <navPoint id="p2">
      <navLabel><text>Chapter 2</text></navLabel>
      <content src="c2.xhtml"/>
    </navPoint>
  </navMap>
</ncx>`)
	files := indexFromEntries(t, map[string][]byte{"EPUB/toc.ncx": ncx})
	parts := navigation.ReadParts(files, opf.Package{NCX: "EPUB/toc.ncx"}, newExtractorWithChapters())
	if len(parts) != 2 {
		t.Fatalf("len(parts) = %d, want 2: %+v", len(parts), parts)
	}
	if parts[0].Title != "Chapter 1" || parts[1].Title != "Chapter 2" {
		t.Fatalf("unexpected parts: %+v", parts)
	}
}

func TestReadPartsFallbackToNavDocument(t *testing.T) {
	// NCX has only 1 valid part (< MinimumParts), so it falls back to Nav.
	ncx := []byte(`<?xml version="1.0"?>
<ncx><navMap>
  <navPoint><navLabel><text>Only One</text></navLabel><content src="c1.xhtml"/></navPoint>
</navMap></ncx>`)
	nav := []byte(`<!DOCTYPE html>
<html><body>
  <nav epub:type="landmarks"><a href="c1.xhtml">Ignore</a></nav>
  <nav epub:type="toc">
    <ol>
      <li><a href="c1.xhtml#s1"><span>Nav</span> One</a></li>
      <li><a href="c2.xhtml">Nav Two</a></li>
      <li><a>No href</a></li>
    </ol>
  </nav>
</body></html>`)
	files := indexFromEntries(t, map[string][]byte{
		"EPUB/toc.ncx":   ncx,
		"EPUB/nav.xhtml": nav,
	})
	parts := navigation.ReadParts(files, opf.Package{NCX: "EPUB/toc.ncx", Nav: "EPUB/nav.xhtml"}, newExtractorWithChapters())
	if len(parts) != 2 {
		t.Fatalf("len(parts) = %d, want 2: %+v", len(parts), parts)
	}
	if parts[0].Title != "Nav One" || parts[1].Title != "Nav Two" {
		t.Fatalf("unexpected nav parts: %+v", parts)
	}
}

func TestReadPartsFromNavWithoutExplicitToc(t *testing.T) {
	nav := []byte(`<!DOCTYPE html>
<html><body>
  <ol>
    <li><a href="c1.xhtml">Fallback One</a></li>
    <li><a href="c2.xhtml">Fallback Two</a></li>
  </ol>
</body></html>`)
	files := indexFromEntries(t, map[string][]byte{
		"EPUB/toc.ncx":   []byte(""), // invalid XML
		"EPUB/nav.xhtml": nav,
	})
	parts := navigation.ReadParts(files, opf.Package{NCX: "EPUB/toc.ncx", Nav: "EPUB/nav.xhtml"}, newExtractorWithChapters())
	if len(parts) != 2 {
		t.Fatalf("len(parts) = %d, want 2: %+v", len(parts), parts)
	}
}

func TestReadPartsFromNavWithDocTocRole(t *testing.T) {
	nav := []byte(`<!DOCTYPE html>
<html><body>
  <nav role="doc-toc">
    <a href="c1.xhtml">Role One</a>
    <a href="c2.xhtml">Role Two</a>
  </nav>
</body></html>`)
	files := indexFromEntries(t, map[string][]byte{"EPUB/nav.xhtml": nav})
	parts := navigation.ReadParts(files, opf.Package{Nav: "EPUB/nav.xhtml"}, newExtractorWithChapters())
	if len(parts) != 2 {
		t.Fatalf("len(parts) = %d, want 2: %+v", len(parts), parts)
	}
}

func TestReadPartsMissingDocuments(t *testing.T) {
	files := indexFromEntries(t, map[string][]byte{"mimetype": []byte("application/epub+zip")})
	if parts := navigation.ReadParts(files, opf.Package{}, newExtractorWithChapters()); parts != nil {
		t.Fatalf("expected nil parts, got %+v", parts)
	}
}

func TestReadPageEntries(t *testing.T) {
	ncx := []byte(`<?xml version="1.0"?>
<ncx>
  <pageList>
    <pageTarget value="1"><navLabel><text>One</text></navLabel><content src="c1.xhtml#p1"/></pageTarget>
    <pageTarget><navLabel><text>ii</text></navLabel><content src="c2.xhtml"/></pageTarget>
    <pageTarget value="3"><navLabel><text>No content</text></navLabel></pageTarget>
  </pageList>
</ncx>`)
	files := indexFromEntries(t, map[string][]byte{"EPUB/toc.ncx": ncx})
	entries := navigation.ReadPageEntries(files, opf.Package{NCX: "EPUB/toc.ncx"})
	if len(entries) != 2 {
		t.Fatalf("len(entries) = %d, want 2: %+v", len(entries), entries)
	}
	if entries[0].Title != "1" || entries[0].Href != "EPUB/c1.xhtml#p1" {
		t.Fatalf("entries[0] = %+v", entries[0])
	}
	if entries[1].Title != "ii" || entries[1].Href != "EPUB/c2.xhtml" {
		t.Fatalf("entries[1] = %+v", entries[1])
	}

	// Missing or invalid NCX returns nil.
	if got := navigation.ReadPageEntries(files, opf.Package{NCX: "EPUB/missing.ncx"}); got != nil {
		t.Fatalf("expected nil for missing NCX, got %+v", got)
	}
}
