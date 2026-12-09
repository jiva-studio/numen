package blobcipher

import (
	"fmt"
	"io"
	"sync"

	"github.com/klauspost/compress/zstd"
)

// Codec seals and opens blobs with one zstd encoder and one decoder for all of them, made at the first call that needs
// them: making either costs far more than compressing a note. It is safe for concurrent use.
type Codec struct {
	once    sync.Once
	encoder *zstd.Encoder
	decoder *zstd.Decoder
	err     error
}

// NewCodec returns a codec that makes its encoder and decoder at the first call that needs them.
func NewCodec() *Codec {
	return &Codec{once: sync.Once{}, encoder: nil, decoder: nil, err: nil}
}

// Seal reads the salt from random and returns the stored bytes of plain. A text body is compressed first.
// It returns ErrTooLarge when the stored size is over 64 MiB or a text body is over 256 MiB.
func (c *Codec) Seal(random io.Reader, revisionKey [32]byte, fileID [16]byte, plain []byte, isText bool) ([]byte, error) {
	payload, flags, err := c.createPayload(plain, isText)
	if err != nil {
		return nil, err
	}
	const chunkSize = 1 << defaultLog2
	if getStoredSize(len(payload), chunkSize) > maxStoredSize {
		return nil, ErrTooLarge
	}
	salt, err := readSalt(random)
	if err != nil {
		return nil, err
	}
	aead, commit, err := deriveKeys(revisionKey, salt)
	if err != nil {
		return nil, err
	}
	h := newHeader(flags, defaultLog2, salt, commit)
	sealer := chunkSealer{aead: aead, header: h, fileID: fileID}
	return append(h[:], sealStream(sealer, createStream(payload), chunkSize)...), nil
}

// Open returns the plain body of a blob made by Seal. Every failure to read the blob is ErrCannotOpen.
func (c *Codec) Open(revisionKey [32]byte, fileID [16]byte, blob []byte) ([]byte, error) {
	h, fields, err := parseHeader(blob)
	if err != nil {
		return nil, err
	}
	sealer, err := newSealerFromHeader(h, revisionKey, fileID)
	if err != nil {
		return nil, err
	}
	stream, err := openStream(sealer, blob[headerSize:], 1<<fields.ChunkLog2)
	if err != nil {
		return nil, err
	}
	payload, err := readPayload(stream)
	if err != nil {
		return nil, err
	}
	if fields.Flags&flagCompressed == 0 {
		return payload, nil
	}
	if err := c.start(); err != nil {
		return nil, err
	}
	return decompress(c.decoder, payload)
}

func (c *Codec) start() error {
	c.once.Do(func() {
		c.encoder, c.decoder, c.err = newZstd()
	})
	return c.err
}

func (c *Codec) createPayload(plain []byte, isText bool) (payload []byte, flags byte, err error) {
	if !isText {
		return plain, 0, nil
	}
	if ComputePaddedLength(len(plain)) > maxPlainSize {
		return nil, 0, ErrTooLarge
	}
	if err := c.start(); err != nil {
		return nil, 0, fmt.Errorf("compress the body: %w", err)
	}
	return c.encoder.EncodeAll(plain, nil), flagCompressed, nil
}
