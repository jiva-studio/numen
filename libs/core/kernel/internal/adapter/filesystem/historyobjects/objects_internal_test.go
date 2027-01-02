package historyobjects

import (
	"bytes"
	"compress/gzip"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestDecompressReportsHeaderAndChecksumErrors(t *testing.T) {
	var buf bytes.Buffer
	writer := gzip.NewWriter(&buf)
	if _, err := writer.Write([]byte("content")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	raw := buf.Bytes()
	raw[len(raw)-8] ^= 1
	if _, err := decompress(raw); !errors.Is(err, gzip.ErrChecksum) {
		t.Errorf("checksum = %v, want gzip.ErrChecksum", err)
	}
	if _, err := decompress([]byte("invalid header")); !errors.Is(err, gzip.ErrHeader) {
		t.Errorf("header = %v, want gzip.ErrHeader", err)
	}
}

func TestGzipWriteRemovesTemporaryFileAfterRenameFailure(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "object")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := writeGzip(target, []byte("content")); err == nil {
		t.Fatal("renamed a file over a directory")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "object" {
		t.Errorf("directory after failed rename = %v", entries)
	}
}
