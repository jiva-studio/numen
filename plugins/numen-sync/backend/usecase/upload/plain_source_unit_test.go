package upload

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
)

// plainFile is the plain bytes of a file as a reader at an offset, failing each read with the error it holds.
type plainFile struct {
	content []byte
	err     error
}

func (f *plainFile) ReadAt(p []byte, off int64) (int, error) {
	if f.err != nil {
		return 0, f.err
	}
	return copy(p, f.content[off:]), nil
}

func newPlainFile(size int) *plainFile {
	content := make([]byte, size)
	for i := range content {
		content[i] = byte(i)
	}
	return &plainFile{content: content}
}

func readPlain(t *testing.T, source *plainSource, off int64, length int) []byte {
	t.Helper()
	p := make([]byte, length)
	n, err := source.ReadAt(p, off)
	if err != nil || n != length {
		t.Fatalf("ReadAt(%d, %d) = %d, %v, want %d bytes", off, length, n, err, length)
	}
	return p
}

func newRestoredSource(t *testing.T, file *plainFile) *plainSource {
	t.Helper()
	source := newPlainSource(file, &fakeDigest{})
	tail := sha256.Sum256(file.content[50:100])
	if err := source.restore(transfer.PlainProgress{HashState: file.content[:100], Hashed: 100, TailHash: tail[:]}); err != nil {
		t.Fatal(err)
	}
	return source
}

func TestPlainSource_RejectsAReadThatStartsBeforeTheLastBlock(t *testing.T) {
	t.Parallel()
	source := newPlainSource(newPlainFile(300), &fakeDigest{})
	readPlain(t, source, 0, 100)
	readPlain(t, source, 100, 100)

	_, err := source.ReadAt(make([]byte, 100), 50)

	if err == nil || !strings.Contains(err.Error(), "read the plain bytes at 50 after 200 of them were hashed") {
		t.Errorf("ReadAt(50) = %v, want the error of a read before the last block", err)
	}
}

func TestPlainSource_RejectsAReadThatEndsPastTheLastBlockBeforeTheHashedEnd(t *testing.T) {
	t.Parallel()
	source := newPlainSource(newPlainFile(300), &fakeDigest{})
	readPlain(t, source, 0, 100)
	readPlain(t, source, 100, 100)

	n, err := source.ReadAt(make([]byte, 100), 150)

	if err == nil || n != 0 {
		t.Errorf("ReadAt(150) = %d, %v, want the error of a read that is neither the last block nor the next bytes", n, err)
	}
}

func TestPlainSource_ReadsTheBytesAfterTheRestoredBlockWithoutCheckingTheBlock(t *testing.T) {
	t.Parallel()
	file := newPlainFile(300)
	source := newRestoredSource(t, file)

	got := readPlain(t, source, 100, 50)

	if !bytes.Equal(got, file.content[100:150]) {
		t.Errorf("bytes after the restored block = %v, want the bytes of the file", got)
	}
}

func TestPlainSource_ReadsTheRestoredBlockAgainFromTheLastBlock(t *testing.T) {
	t.Parallel()
	file := newPlainFile(300)
	source := newRestoredSource(t, file)
	readPlain(t, source, 50, 50)

	file.err = errors.New("the file is read again")
	got := readPlain(t, source, 50, 50)

	if !bytes.Equal(got, file.content[50:100]) {
		t.Errorf("the block read again = %v, want the restored block", got)
	}
}

func TestPlainSource_ReturnsTheFailureOfTheReadOfTheRestoredBlock(t *testing.T) {
	t.Parallel()
	file := newPlainFile(300)
	source := newRestoredSource(t, file)
	file.err = errors.New("the file cannot be read")

	_, err := source.ReadAt(make([]byte, 50), 50)

	if !errors.Is(err, file.err) {
		t.Errorf("ReadAt(50) = %v, want the failure of the file", err)
	}
}

func TestPlainSource_ReturnsNoBytesOfARestoredBlockThatChanged(t *testing.T) {
	t.Parallel()
	file := newPlainFile(300)
	source := newRestoredSource(t, file)
	file.content[60]++

	n, err := source.ReadAt(make([]byte, 50), 50)

	if !errors.Is(err, ErrFileChanged) || n != 0 {
		t.Errorf("ReadAt(50) = %d, %v, want no bytes and ErrFileChanged", n, err)
	}
}

func TestPlainSource_RejectsAReadBeforeTheHashedEndWithoutAStoredBlock(t *testing.T) {
	t.Parallel()
	file := newPlainFile(300)
	source := newPlainSource(file, &fakeDigest{})
	if err := source.restore(transfer.PlainProgress{HashState: file.content[:100], Hashed: 100, TailHash: nil}); err != nil {
		t.Fatal(err)
	}

	_, err := source.ReadAt(make([]byte, 50), 50)

	if err == nil || errors.Is(err, ErrFileChanged) {
		t.Errorf("ReadAt(50) = %v, want the error of a read before the hashed end", err)
	}
}

func TestPlainSource_RejectsAReadEndingAtTheHashedEndOutsideTheLastBlock(t *testing.T) {
	t.Parallel()
	file := newPlainFile(300)
	source := newRestoredSource(t, file)
	readPlain(t, source, 100, 50)

	_, err := source.ReadAt(make([]byte, 100), 50)

	if err == nil || !strings.Contains(err.Error(), "read the plain bytes at 50 after 150 of them were hashed") {
		t.Errorf("ReadAt(50) = %v, want the error of a read outside the last block", err)
	}
}

func TestPlainSource_ReturnsTheFailuresOfItsHash(t *testing.T) {
	t.Parallel()
	rejected := errors.New("the hash rejected")

	if _, err := newPlainSource(newPlainFile(10), &fakeDigest{writeErr: rejected}).ReadAt(make([]byte, 5), 0); !errors.Is(err, rejected) {
		t.Errorf("ReadAt = %v, want the failure to hash", err)
	}
	if _, err := newPlainSource(newPlainFile(10), &fakeDigest{saveErr: rejected}).save(); !errors.Is(err, rejected) {
		t.Errorf("save = %v, want the failure to keep the hash", err)
	}
	if err := newPlainSource(newPlainFile(10), &fakeDigest{restoreErr: rejected}).restore(transfer.PlainProgress{}); !errors.Is(err, rejected) {
		t.Errorf("restore = %v, want the failure to restore the hash", err)
	}
}

func TestPlainSource_IsWholeOnlyForTheSizeOfTheHashedBytes(t *testing.T) {
	t.Parallel()
	file := newPlainFile(10)
	source := newPlainSource(file, &fakeDigest{})
	readPlain(t, source, 0, 10)
	sum := sha256.Sum256(file.content)

	if !source.isWhole(10, hex.EncodeToString(sum[:])) {
		t.Error("isWhole(10) = false for the 10 bytes hashed, want true")
	}
	if source.isWhole(11, hex.EncodeToString(sum[:])) {
		t.Error("isWhole(11) = true for 10 bytes hashed, want false")
	}
}
