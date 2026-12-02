package archive_test

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"testing"

	"github.com/jiva-studio/numen/plugins/readers-epub/backend/epub/archive"
)

func buildZip(t *testing.T, entries map[string][]byte) *zip.Reader {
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
	return zr
}

func TestCreateIndex(t *testing.T) {
	zr := buildZip(t, map[string][]byte{
		"EPUB/./ch1.xhtml": []byte("hello"),
		"META-INF/a.xml":   []byte("meta"),
	})
	idx := archive.CreateIndex(zr)
	if len(idx) != 2 {
		t.Fatalf("len(idx) = %d, want 2", len(idx))
	}
	if idx["EPUB/ch1.xhtml"] == nil {
		t.Fatalf("expected cleaned path EPUB/ch1.xhtml in index, got %v", idx)
	}
	if idx["META-INF/a.xml"] == nil {
		t.Fatalf("expected META-INF/a.xml in index")
	}
}

func TestReadEntryAndReadBounded(t *testing.T) {
	zr := buildZip(t, map[string][]byte{
		"small.txt": []byte("hello world"),
	})
	idx := archive.CreateIndex(zr)
	f := idx["small.txt"]

	got, ok := archive.ReadEntry(f)
	if !ok || string(got) != "hello world" {
		t.Fatalf("ReadEntry = (%q, %v), want (%q, true)", got, ok, "hello world")
	}

	// Nil file returns false.
	if raw, ok := archive.ReadBounded(nil, 100); ok || raw != nil {
		t.Fatalf("ReadBounded(nil) = (%v, %v), want (nil, false)", raw, ok)
	}

	// Entry exceeding bound returns false.
	if raw, ok := archive.ReadBounded(f, 5); ok || raw != nil {
		t.Fatalf("ReadBounded over limit = (%v, %v), want (nil, false)", raw, ok)
	}

	// Entry equal to bound succeeds.
	got, ok = archive.ReadBounded(f, int64(len("hello world")))
	if !ok || string(got) != "hello world" {
		t.Fatalf("ReadBounded exact limit = (%q, %v), want (%q, true)", got, ok, "hello world")
	}
}

func TestReadBoundedCorruptEntry(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.CreateHeader(&zip.FileHeader{
		Name:   "bad.txt",
		Method: zip.Deflate,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("some compressible content repeated repeated repeated")); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}

	// Corrupt the compressed payload bytes right after the local file header.
	raw := bytes.Clone(buf.Bytes())
	nameLen := binary.LittleEndian.Uint16(raw[26:28])
	extraLen := binary.LittleEndian.Uint16(raw[28:30])
	dataStart := 30 + int(nameLen) + int(extraLen)
	raw[dataStart] ^= 0xFF
	raw[dataStart+1] ^= 0xFF

	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := archive.ReadBounded(zr.File[0], 1024); ok || got != nil {
		t.Fatalf("ReadBounded on corrupt entry = (%v, %v), want (nil, false)", got, ok)
	}
}

func TestReadBoundedUnsupportedMethod(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create("entry.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("abc")); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}

	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	// Force an unregistered compression method so f.Open() returns zip.ErrAlgorithm.
	zr.File[0].Method = 99
	if got, ok := archive.ReadBounded(zr.File[0], 1024); ok || got != nil {
		t.Fatalf("ReadBounded on unsupported method = (%v, %v), want (nil, false)", got, ok)
	}
}

func TestDecodeXMLAndNewXMLDecoder(t *testing.T) {
	raw := []byte(`<?xml version="1.0" encoding="ISO-8859-1"?><root><item>val</item></root>`)
	var doc struct {
		Item string `xml:"item"`
	}
	if err := archive.DecodeXML(raw, &doc); err != nil {
		t.Fatalf("DecodeXML error: %v", err)
	}
	if doc.Item != "val" {
		t.Fatalf("doc.Item = %q, want %q", doc.Item, "val")
	}

	if err := archive.DecodeXML([]byte(""), &doc); err == nil {
		t.Fatalf("DecodeXML on empty input expected error, got nil")
	}

	dec := archive.NewXMLDecoder(raw)
	if dec.Strict {
		t.Fatalf("NewXMLDecoder.Strict = true, want false")
	}
}
