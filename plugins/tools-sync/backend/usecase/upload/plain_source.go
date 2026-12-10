package upload

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

// plainSource gives the sealer the plain bytes of a file and hashes each of them once, in the order of the file. The
// sealer reads a chunk again when a part ends inside it: that read is answered from the last block, so both parts
// seal the same bytes. After a break the first read is that block again; it is read from the file and must match the
// hash of the block kept with the upload.
type plainSource struct {
	reader io.ReaderAt
	hasher ports.Digest
	hashed int64
	last   []byte
	lastAt int64
	tail   []byte
}

func newPlainSource(reader io.ReaderAt, hasher ports.Digest) *plainSource {
	return &plainSource{reader: reader, hasher: hasher, hashed: 0, last: nil, lastAt: 0, tail: nil}
}

func (s *plainSource) ReadAt(p []byte, off int64) (int, error) {
	end := off + int64(len(p))
	switch {
	case s.last != nil && off >= s.lastAt && end <= s.lastAt+int64(len(s.last)):
		return copy(p, s.last[off-s.lastAt:]), nil
	case s.last == nil && s.tail != nil && end == s.hashed:
		return s.readTail(p, off)
	case off == s.hashed:
		return s.readNext(p, off)
	}
	return 0, fmt.Errorf("read the plain bytes at %d after %d of them were hashed", off, s.hashed)
}

func (s *plainSource) readTail(p []byte, off int64) (int, error) {
	n, err := s.reader.ReadAt(p, off)
	if err != nil {
		return n, err
	}
	if sum := sha256.Sum256(p); !bytes.Equal(sum[:], s.tail) {
		return 0, ErrFileChanged
	}
	s.tail = nil
	s.keepLast(p, off)
	return n, nil
}

func (s *plainSource) readNext(p []byte, off int64) (int, error) {
	n, err := s.reader.ReadAt(p, off)
	if _, hashErr := s.hasher.Write(p[:n]); hashErr != nil {
		return 0, fmt.Errorf("hash the plain bytes: %w", hashErr)
	}
	s.hashed += int64(n)
	s.keepLast(p[:n], off)
	return n, err
}

func (s *plainSource) keepLast(p []byte, off int64) {
	s.last, s.lastAt = append(s.last[:0], p...), off
}

func (s *plainSource) save() (transfer.PlainProgress, error) {
	hash, err := s.hasher.Save()
	if err != nil {
		return transfer.PlainProgress{}, fmt.Errorf("keep the hash of the plain bytes: %w", err)
	}
	tail := s.tail
	if s.last != nil {
		sum := sha256.Sum256(s.last)
		tail = sum[:]
	}
	return transfer.PlainProgress{HashState: hash, Hashed: s.hashed, TailHash: tail}, nil
}

func (s *plainSource) restore(progress transfer.PlainProgress) error {
	if err := s.hasher.Restore(progress.HashState); err != nil {
		return fmt.Errorf("restore the hash of the plain bytes: %w", err)
	}
	s.hashed, s.tail = progress.Hashed, progress.TailHash
	return nil
}

func (s *plainSource) isWhole(size int64, expected string) bool {
	return s.hashed == size && hex.EncodeToString(s.hasher.Sum()) == expected
}
