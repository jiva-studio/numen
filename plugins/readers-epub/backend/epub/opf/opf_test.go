package opf_test

import (
	"archive/zip"
	"bytes"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/plugins/readers-epub/backend/epub/archive"
	"github.com/jiva-studio/numen/plugins/readers-epub/backend/epub/opf"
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

func TestReadErrors(t *testing.T) {
	t.Run("missing package file", func(t *testing.T) {
		files := indexFromEntries(t, map[string][]byte{"mimetype": []byte("application/epub+zip")})
		_, err := opf.Read(files, "EPUB/package.opf")
		if !errors.Is(err, opf.ErrNoPackage) {
			t.Fatalf("err = %v, want %v", err, opf.ErrNoPackage)
		}
	})

	t.Run("malformed XML", func(t *testing.T) {
		files := indexFromEntries(t, map[string][]byte{"EPUB/package.opf": []byte("")})
		_, err := opf.Read(files, "EPUB/package.opf")
		if !errors.Is(err, opf.ErrNoPackage) {
			t.Fatalf("err = %v, want %v", err, opf.ErrNoPackage)
		}
	})
}

func TestReadFullPackage(t *testing.T) {
	pkgXML := []byte(`<?xml version="1.0" encoding="UTF-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="uid">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:other="http://example.com/other">
    <other:title>Ignored Title</other:title>
    <dc:title>  First   Title  </dc:title>
    <dc:title>Second Title</dc:title>
    <meta property="rendition:layout">pre-paginated</meta>
    <meta property="rendition:layout" refines="#c1">reflowable</meta>
    <meta property="rendition:layout">unknown-value</meta>
  </metadata>
  <manifest>
    <item id="" href="ignored.xhtml" media-type="application/xhtml+xml"/>
    <item id="emptyhref" href="" media-type="application/xhtml+xml"/>
    <item id="ncx1" href="other.ncx" media-type="application/x-dtbncx+xml"/>
    <item id="ncx2" href="toc.ncx" media-type="application/x-dtbncx+xml"/>
    <item id="nav" href="nav.xhtml" media-type="application/xhtml+xml" properties="nav"/>
    <item id="c1" href="text/c1.xhtml" media-type="application/xhtml+xml"/>
    <item id="c2" href="text/c2.xhtml" media-type="application/xhtml+xml"/>
    <item id="c3" href="text/c3.svg" media-type="image/svg+xml"/>
  </manifest>
  <guide/>
  <spine toc="ncx2" page-progression-direction="RTL">
    <itemref idref="c1"/>
    <other/>
    <itemref idref="c2" linear="no" properties="rendition:layout-reflowable"/>
    <itemref idref="c3" properties="rendition:layout-pre-paginated"/>
  </spine>
</package>`)

	files := indexFromEntries(t, map[string][]byte{"EPUB/package.opf": pkgXML})
	got, err := opf.Read(files, "EPUB/package.opf")
	if err != nil {
		t.Fatalf("Read error: %v", err)
	}
	if got.Title != "First Title" {
		t.Fatalf("Title = %q, want %q", got.Title, "First Title")
	}
	if got.Layout != opf.PrePaginated {
		t.Fatalf("Layout = %q, want %q", got.Layout, opf.PrePaginated)
	}
	if got.Direction != opf.RightToLeft {
		t.Fatalf("Direction = %q, want %q", got.Direction, opf.RightToLeft)
	}
	if got.NCX != "EPUB/toc.ncx" {
		t.Fatalf("NCX = %q, want %q", got.NCX, "EPUB/toc.ncx")
	}
	if got.Nav != "EPUB/nav.xhtml" {
		t.Fatalf("Nav = %q, want %q", got.Nav, "EPUB/nav.xhtml")
	}
	// metadata (2), manifest (4), guide (6), spine (8)
	if got.SpineStep != 8 {
		t.Fatalf("SpineStep = %d, want 8", got.SpineStep)
	}
	if len(got.Spine) != 3 {
		t.Fatalf("len(Spine) = %d, want 3", len(got.Spine))
	}
	if got.Spine[0].Path != "EPUB/text/c1.xhtml" || !got.Spine[0].IsLinear || got.Spine[0].Layout != opf.PrePaginated || got.Spine[0].Step != 2 {
		t.Fatalf("Spine[0] = %+v", got.Spine[0])
	}
	// <other/> is child 2 (step 4), so c2 is child 3 (step 6).
	if got.Spine[1].Path != "EPUB/text/c2.xhtml" || got.Spine[1].IsLinear || got.Spine[1].Layout != opf.Reflowable || got.Spine[1].Step != 6 {
		t.Fatalf("Spine[1] = %+v", got.Spine[1])
	}
	if got.Spine[2].Path != "EPUB/text/c3.svg" || got.Spine[2].MediaType != opf.MediaSVG || got.Spine[2].Layout != opf.PrePaginated || got.Spine[2].Step != 8 {
		t.Fatalf("Spine[2] = %+v", got.Spine[2])
	}
}

func TestReadLayoutAndDirectionVariants(t *testing.T) {
	pkgXML := []byte(`<?xml version="1.0"?>
<package>
  <metadata>
    <title>Bare Title</title>
    <meta property="rendition:layout">pre-paginated</meta>
    <meta property="rendition:layout">reflowable</meta>
  </metadata>
  <manifest>
    <item id="c1" href="c1.xhtml" media-type="application/xhtml+xml"/>
  </manifest>
  <spine page-progression-direction="ltr">
    <itemref idref="c1"/>
  </spine>
</package>`)
	files := indexFromEntries(t, map[string][]byte{"package.opf": pkgXML})
	got, err := opf.Read(files, "package.opf")
	if err != nil {
		t.Fatalf("Read error: %v", err)
	}
	if got.Title != "Bare Title" {
		t.Fatalf("Title = %q, want %q", got.Title, "Bare Title")
	}
	if got.Layout != opf.Reflowable {
		t.Fatalf("Layout = %q, want %q", got.Layout, opf.Reflowable)
	}
	if got.Direction != opf.LeftToRight {
		t.Fatalf("Direction = %q, want %q", got.Direction, opf.LeftToRight)
	}

	// Default direction when unspecified or unknown.
	pkgDefault := []byte(`<package><metadata><title>T</title></metadata><manifest/><spine page-progression-direction="default"/></package>`)
	files = indexFromEntries(t, map[string][]byte{"package.opf": pkgDefault})
	got, err = opf.Read(files, "package.opf")
	if err != nil {
		t.Fatalf("Read error: %v", err)
	}
	if got.Direction != opf.DefaultDirection {
		t.Fatalf("Direction = %q, want %q", got.Direction, opf.DefaultDirection)
	}
}
