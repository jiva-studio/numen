package container_test

import (
	"archive/zip"
	"bytes"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/plugins/readers-epub/backend/epub/archive"
	"github.com/jiva-studio/numen/plugins/readers-epub/backend/epub/container"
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

func TestReadPackagePath(t *testing.T) {
	t.Run("missing container", func(t *testing.T) {
		files := indexFromEntries(t, map[string][]byte{"mimetype": []byte("application/epub+zip")})
		_, err := container.ReadPackagePath(files)
		if !errors.Is(err, container.ErrNoContainer) {
			t.Fatalf("err = %v, want %v", err, container.ErrNoContainer)
		}
	})

	t.Run("malformed XML", func(t *testing.T) {
		files := indexFromEntries(t, map[string][]byte{
			"META-INF/container.xml": []byte(""),
		})
		_, err := container.ReadPackagePath(files)
		if !errors.Is(err, container.ErrNoContainer) {
			t.Fatalf("err = %v, want %v", err, container.ErrNoContainer)
		}
	})

	t.Run("no rootfile", func(t *testing.T) {
		files := indexFromEntries(t, map[string][]byte{
			"META-INF/container.xml": []byte(`<container><rootfiles><rootfile full-path=""/></rootfiles></container>`),
		})
		_, err := container.ReadPackagePath(files)
		if !errors.Is(err, container.ErrNoContainer) {
			t.Fatalf("err = %v, want %v", err, container.ErrNoContainer)
		}
	})

	t.Run("prefers oebps-package media type", func(t *testing.T) {
		files := indexFromEntries(t, map[string][]byte{
			"META-INF/container.xml": []byte(`<?xml version="1.0"?>
<container version="1.0">
  <rootfiles>
    <rootfile full-path="other/alt.opf" media-type="application/xml"/>
    <rootfile full-path="EPUB/package.opf" media-type="application/oebps-package+xml"/>
  </rootfiles>
</container>`),
		})
		got, err := container.ReadPackagePath(files)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != "EPUB/package.opf" {
			t.Fatalf("got %q, want %q", got, "EPUB/package.opf")
		}
	})

	t.Run("falls back to first rootfile when media-type differs", func(t *testing.T) {
		files := indexFromEntries(t, map[string][]byte{
			"META-INF/container.xml": []byte(`<?xml version="1.0"?>
<container version="1.0">
  <rootfiles>
    <rootfile full-path="" media-type="application/xml"/>
    <rootfile full-path="OEBPS/content.opf" media-type="application/xml"/>
    <rootfile full-path="OEBPS/second.opf" media-type="application/xml"/>
  </rootfiles>
</container>`),
		})
		got, err := container.ReadPackagePath(files)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != "OEBPS/content.opf" {
			t.Fatalf("got %q, want %q", got, "OEBPS/content.opf")
		}
	})
}

func TestReadEncryptedPaths(t *testing.T) {
	t.Run("no encryption file", func(t *testing.T) {
		files := indexFromEntries(t, map[string][]byte{"mimetype": []byte("application/epub+zip")})
		if got := container.ReadEncryptedPaths(files); got != nil {
			t.Fatalf("got %v, want nil", got)
		}
	})

	t.Run("valid encryption file", func(t *testing.T) {
		files := indexFromEntries(t, map[string][]byte{
			"META-INF/encryption.xml": []byte(`<?xml version="1.0"?>
<encryption>
  <EncryptedData>
    <CipherData><CipherReference URI="EPUB/ch1.xhtml"/></CipherData>
  </EncryptedData>
  <EncryptedData>
    <CipherData><CipherReference URI=""/></CipherData>
  </EncryptedData>
  <EncryptedData>
    <CipherData><CipherReference URI="EPUB/fonts/a.otf"/></CipherData>
  </EncryptedData>
</encryption>`),
		})
		got := container.ReadEncryptedPaths(files)
		if !got["EPUB/ch1.xhtml"] || !got["EPUB/fonts/a.otf"] || len(got) != 2 {
			t.Fatalf("got %v, want EPUB/ch1.xhtml and EPUB/fonts/a.otf", got)
		}
	})
}
