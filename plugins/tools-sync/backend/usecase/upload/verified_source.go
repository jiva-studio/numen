package upload

import (
	"crypto/sha256"
	"encoding/hex"
	"io"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
)

// verifiedSource supplies the sealer with ranges from blocks of a verified file.
type verifiedSource struct {
	reader io.ReaderAt
	size   int64
	hashes [][sha256.Size]byte
	block  []byte
	index  int64
}

func verifySource(reader io.ReaderAt, size int64, expected string) (*verifiedSource, error) {
	s := &verifiedSource{reader: reader, size: size, hashes: nil, block: make([]byte, min(size, int64(host.MaxReadBytes))), index: -1}
	whole := sha256.New()
	for start := int64(0); start < size; start += host.MaxReadBytes {
		block := s.block[:min(int64(len(s.block)), size-start)]
		if _, err := reader.ReadAt(block, start); err != nil {
			return nil, err
		}
		whole.Write(block)
		s.hashes = append(s.hashes, sha256.Sum256(block))
	}
	if hex.EncodeToString(whole.Sum(nil)) != expected {
		return nil, ErrFileChanged
	}
	return s, nil
}

func (s *verifiedSource) ReadAt(p []byte, start int64) (int, error) {
	if start < 0 {
		return 0, host.ErrInvalidRange
	}
	n := 0
	for n < len(p) && start < s.size {
		index := start / host.MaxReadBytes
		offset := index * host.MaxReadBytes
		block := s.block[:min(int64(len(s.block)), s.size-offset)]
		if s.index != index {
			s.index = -1
			if _, err := s.reader.ReadAt(block, offset); err != nil {
				return n, err
			}
			if sha256.Sum256(block) != s.hashes[index] {
				return n, ErrFileChanged
			}
			s.index = index
		}
		count := copy(p[n:], block[start-offset:])
		n += count
		start += int64(count)
	}
	if n < len(p) {
		return n, io.EOF
	}
	return n, nil
}
