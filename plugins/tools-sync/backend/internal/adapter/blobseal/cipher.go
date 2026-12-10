// Package blobseal seals and opens sync file bodies in the v1 blob format.
package blobseal

import (
	"errors"
	"io"

	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/blobcipher"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

const (
	headerSize       = 56
	lengthPrefixSize = 8
)

// Cipher translates the plugin blob ports to the v1 cipher. The copies of a cipher share one codec.
type Cipher struct{ codec *blobcipher.Codec }

// New returns a cipher with a codec of its own.
func New() Cipher { return Cipher{codec: blobcipher.NewCodec()} }

func (c Cipher) Seal(random io.Reader, key [32]byte, fileID [16]byte, plain []byte, isCompressible bool) ([]byte, error) {
	blob, err := c.codec.Seal(random, key, fileID, plain, isCompressible)
	return blob, mapError(err)
}

func (Cipher) GenerateSalt(random io.Reader) ([16]byte, error) {
	return blobcipher.GenerateSalt(random)
}

func (Cipher) NewSealer(key [32]byte, fileID, salt [16]byte, plainSize int64) (ports.StoredBlob, error) {
	sealer, err := blobcipher.NewSealer(key, fileID, salt, plainSize)
	if err != nil {
		return nil, mapError(err)
	}
	return storedBlob{Sealer: sealer}, nil
}

type storedBlob struct{ *blobcipher.Sealer }

func (b storedBlob) GetStoredSize() int64 { return b.StoredSize() }

func (c Cipher) Open(key [32]byte, fileID [16]byte, blob []byte) ([]byte, error) {
	plain, err := c.codec.Open(key, fileID, blob)
	return plain, mapError(err)
}

func (Cipher) OpenStream(key [32]byte, fileID [16]byte, stored io.Reader) (ports.PlainBlob, error) {
	plain, err := blobcipher.OpenStream(key, fileID, stored)
	if err != nil {
		return nil, mapError(err)
	}
	return plainBlob{PlainReader: plain}, nil
}

func (Cipher) OpenStreamFrom(key [32]byte, fileID [16]byte, header []byte, nextChunk uint64, plainSize int64, stored io.Reader) (ports.PlainBlob, error) {
	if len(header) != headerSize {
		return nil, transfer.ErrCannotOpenBlob
	}
	plain, err := blobcipher.OpenStreamFrom(key, fileID, [headerSize]byte(header), nextChunk, plainSize, stored)
	if err != nil {
		return nil, mapError(err)
	}
	return plainBlob{PlainReader: plain}, nil
}

func (Cipher) GetBlobOffsets(header []byte, nextChunk uint64) (int64, int64, bool) {
	if nextChunk == 0 {
		return 0, 0, true
	}
	if len(header) != headerSize {
		return 0, 0, false
	}
	parsed, err := blobcipher.ParseHeader(header)
	if err != nil {
		return 0, 0, false
	}
	return blobcipher.GetChunkOffset(parsed.ChunkLog2, nextChunk), getPlainOffset(parsed.ChunkLog2, nextChunk), true
}

type plainBlob struct{ *blobcipher.PlainReader }

func (b plainBlob) GetHeader() []byte {
	header := b.Header()
	return header[:]
}

func (b plainBlob) GetChunkIndex() uint64 { return b.ChunkIndex() }

func (b plainBlob) Read(p []byte) (int, error) {
	n, err := b.PlainReader.Read(p)
	return n, mapError(err)
}

type cipherError struct {
	error
	kind error
}

func (e cipherError) Is(target error) bool { return target == e.kind }

func (e cipherError) Unwrap() error { return e.error }

func mapError(err error) error {
	switch {
	case errors.Is(err, blobcipher.ErrTooLarge):
		return cipherError{error: err, kind: transfer.ErrBlobTooLarge}
	case errors.Is(err, blobcipher.ErrCannotOpen):
		return cipherError{error: err, kind: transfer.ErrCannotOpenBlob}
	default:
		return err
	}
}

// GetReceivedBytes reads the completed payload size from a valid stored header.
func GetReceivedBytes(header []byte, nextChunk uint64) int64 {
	parsed, err := blobcipher.ParseHeader(header)
	if err != nil || nextChunk == 0 {
		return 0
	}
	return getPlainOffset(parsed.ChunkLog2, nextChunk)
}

func getPlainOffset(chunkLog2 uint8, nextChunk uint64) int64 {
	return checkedint.ClampUint64ToInt64(nextChunk)<<chunkLog2 - lengthPrefixSize
}
