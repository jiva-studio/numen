package upload

import (
	"bytes"
	"errors"
	"io"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
)

func TestVerifiedSourceRejectsAChangedBlockWhenTheSealerReadsIt(t *testing.T) {
	content := bytes.Repeat([]byte("a"), host.MaxReadBytes+2)
	source, err := verifySource(bytes.NewReader(content), int64(len(content)), note.Hash(content))
	if err != nil {
		t.Fatal(err)
	}
	content[host.MaxReadBytes]++
	var sample [4]byte
	n, err := source.ReadAt(sample[:], host.MaxReadBytes-2)
	if n != 2 || !errors.Is(err, ErrFileChanged) {
		t.Fatalf("read %d bytes, error = %v", n, err)
	}
}

func TestVerifiedSourceReturnsOverlappingRangesAndTheFinalShortRead(t *testing.T) {
	content := []byte("the same block")
	source, err := verifySource(bytes.NewReader(content), int64(len(content)), note.Hash(content))
	if err != nil {
		t.Fatal(err)
	}
	var sample [5]byte
	if n, err := source.ReadAt(sample[:], 0); n != 5 || err != nil || string(sample[:]) != "the s" {
		t.Fatalf("first range = %q, %d, %v", sample, n, err)
	}
	if n, err := source.ReadAt(sample[:], 12); n != 2 || !errors.Is(err, io.EOF) || string(sample[:n]) != "ck" {
		t.Fatalf("last range = %q, %d, %v", sample[:n], n, err)
	}
}

func TestVerifiedSourcePropagatesReadErrors(t *testing.T) {
	failure := errors.New("disk unavailable")
	reader := funcReaderAt(func([]byte, int64) (int, error) { return 0, failure })
	if _, err := verifySource(reader, 1, note.Hash([]byte("a"))); !errors.Is(err, failure) {
		t.Fatalf("verification error = %v", err)
	}
	source, err := verifySource(bytes.NewReader([]byte("a")), 1, note.Hash([]byte("a")))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := source.ReadAt(make([]byte, 1), -1); !errors.Is(err, host.ErrInvalidRange) {
		t.Fatalf("negative offset error = %v", err)
	}
	source.reader = reader
	if _, err := source.ReadAt(make([]byte, 1), 0); !errors.Is(err, failure) {
		t.Fatalf("range error = %v", err)
	}
}
