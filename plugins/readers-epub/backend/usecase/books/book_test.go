package books

import (
	"archive/zip"
	"bytes"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/readers-epub/backend/internal/testsupport"
)

func createMinimalEpub(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	write := func(name, content string) {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("failed to create zip entry %s: %v", name, err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatalf("failed to write zip entry %s: %v", name, err)
		}
	}

	write("mimetype", "application/epub+zip")
	write("META-INF/container.xml", `<?xml version="1.0"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles>
    <rootfile full-path="EPUB/package.opf" media-type="application/oebps-package+xml"/>
  </rootfiles>
</container>`)
	write("EPUB/package.opf", `<?xml version="1.0" encoding="utf-8"?>
<package xmlns="http://www.idpf.org/2007/opf" unique-identifier="pub-id" version="3.0">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
    <dc:title>Test Book</dc:title>
  </metadata>
  <manifest>
    <item id="c1" href="chapter1.xhtml" media-type="application/xhtml+xml"/>
  </manifest>
  <spine>
    <itemref idref="c1"/>
  </spine>
</package>`)
	write("EPUB/chapter1.xhtml", `<?xml version="1.0" encoding="utf-8"?>
<html xmlns="http://www.w3.org/1999/xhtml">
<head><title>Chapter 1</title></head>
<body><p>Hello reader epub</p></body>
</html>`)

	if err := zw.Close(); err != nil {
		t.Fatalf("failed to close zip writer: %v", err)
	}
	return buf.Bytes()
}

func TestGetBookReturnsTheBookOfTheFile(t *testing.T) {
	files := testsupport.NewVault("vault")
	files.SetFile("inside.epub", createMinimalEpub(t))

	book, err := NewReader(openVault(files)).GetBook(t.Context(), "inside.epub")

	if err != nil || book.Title != "Test Book" {
		t.Errorf("GetBook = %+v (%v), want the title Test Book", book, err)
	}
}

func TestAFailureToReadTheFileHasItsKind(t *testing.T) {
	for failure, want := range map[error]Error{
		host.ErrOutside:    {Kind: KindPermissionDenied, Message: "path traversal outside allowed scope: path outside allowed vault root"},
		host.ErrNoVault:    {Kind: KindPermissionDenied, Message: "read book guide.epub: " + host.ErrNoVault.Error()},
		host.ErrFileAbsent: {Kind: KindFailedPrecondition, Message: "This file is not on this device."},
		host.ErrNotExist:   {Kind: KindNotFound, Message: "read book guide.epub: " + host.ErrNotExist.Error()},
	} {
		files := testsupport.NewVault("vault")
		files.SetError("Read", failure)
		books := NewReader(openVault(files))
		t.Cleanup(books.Close)

		_, openErr := books.GetBook(t.Context(), "guide.epub")
		_, markupErr := books.ReadBookMarkup(t.Context(), "guide.epub", "EPUB/chapter1.xhtml")
		files.SetError("StatFile", failure)
		_, entryErr := books.ReadBookEntry(t.Context(), "guide.epub", "EPUB/cover.png", nil)
		_, placeErr := books.GetCfi(t.Context(), "guide.epub", 0)

		for name, err := range map[string]error{"GetBook": openErr, "ReadBookMarkup": markupErr, "ReadBookEntry": entryErr, "GetCfi": placeErr} {
			// The cache of ReadBookEntry adds its own text to the cause.
			if codeOf(err) != want.Kind || (err.Error() != want.Message && name != "ReadBookEntry") {
				t.Errorf("%s with %v = %v, want kind %d and %q", name, failure, err, want.Kind, want.Message)
			}
		}
	}
}

func TestReaderPartsPagesAndErrors(t *testing.T) {
	book := writeBook(t)
	files, name := book.files, book.name
	files.SetFile("bad.epub", []byte("not an epub"))
	files.SetFile("enc.epub", testsupport.CreateEncryptedEpub(t))
	books := NewReader(openVault(files))
	t.Cleanup(books.Close)
	ctx := t.Context()

	resp, err := books.GetBook(ctx, name)
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Parts) != 2 || len(resp.Pages) != 2 {
		t.Errorf("got %d parts and %d pages, want 2 and 2", len(resp.Parts), len(resp.Pages))
	}

	if _, err := books.GetBook(ctx, ""); codeOf(err) != KindInvalidArgument {
		t.Errorf("GetBook(\"\") = %v, want invalid_argument", err)
	}
	if _, err := books.GetBook(ctx, "bad.epub"); codeOf(err) != KindFailedPrecondition {
		t.Errorf("GetBook(bad.epub) = %v, want failed_precondition", err)
	}
	if _, err := books.ReadBookMarkup(ctx, "", ""); codeOf(err) != KindInvalidArgument {
		t.Errorf("ReadBookMarkup(\"\") = %v, want invalid_argument", err)
	}
	if _, err := books.ReadBookEntry(ctx, "enc.epub", "EPUB/c1.xhtml", nil); codeOf(err) != KindFailedPrecondition {
		t.Errorf("ReadBookEntry(enc.epub) = %v, want failed_precondition", err)
	}
}
