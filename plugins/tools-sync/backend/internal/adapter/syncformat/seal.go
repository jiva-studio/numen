// Package syncformat holds the sealed and JSON forms Numen Sync keeps and sends: the metadata of revisions, the bodies
// and keys of shares, the owner state, the messages and the links.
package syncformat

import (
	"bytes"
	"errors"
	"fmt"
	"io"

	"golang.org/x/crypto/chacha20poly1305"
)

const (
	sealVersion = 0x01
	padStep     = 64
)

var errCannotOpen = errors.New("the sealed data cannot be opened")

var errFirstEpoch = errors.New("the first epoch has no previous key")

// Format seals, opens, encodes and decodes the data of Numen Sync.
type Format struct{}

// New returns the format of the data of Numen Sync.
func New() Format { return Format{} }

func seal(random io.Reader, key [32]byte, associated, plain []byte) ([]byte, error) {
	aead, err := chacha20poly1305.NewX(key[:])
	// gomutants:disable-next-line BRANCH_IF reason="key is [32]byte, which always matches chacha20poly1305.KeySize"
	if err != nil {
		// gomutants:disable-next-line reason="unreachable because key is [32]byte"
		return nil, fmt.Errorf("make the cipher: %w", err)
	}
	nonce := make([]byte, chacha20poly1305.NonceSizeX)
	if _, err := io.ReadFull(random, nonce); err != nil {
		return nil, fmt.Errorf("read a nonce: %w", err)
	}
	sealed := append([]byte{sealVersion}, nonce...)
	return aead.Seal(sealed, nonce, plain, associated), nil
}

func open(key [32]byte, associated, sealed []byte) ([]byte, error) {
	// gomutants:disable-next-line CONDITIONALS_BOUNDARY,INTEGER_INCREMENT reason="aead.Open rejects any ciphertext shorter than the 16-byte tag with errCannotOpen"
	if len(sealed) < 1+chacha20poly1305.NonceSizeX || sealed[0] != sealVersion {
		return nil, errCannotOpen
	}
	aead, err := chacha20poly1305.NewX(key[:])
	// gomutants:disable-next-line BRANCH_IF reason="key is [32]byte, which always matches chacha20poly1305.KeySize"
	if err != nil {
		// gomutants:disable-next-line reason="unreachable because key is [32]byte"
		return nil, fmt.Errorf("make the cipher: %w", err)
	}
	nonce, body := sealed[1:1+chacha20poly1305.NonceSizeX], sealed[1+chacha20poly1305.NonceSizeX:]
	plain, err := aead.Open(nil, nonce, body, associated)
	if err != nil {
		return nil, errCannotOpen
	}
	return plain, nil
}

func pad(plain []byte) []byte {
	return append(plain, bytes.Repeat([]byte{' '}, (padStep-len(plain)%padStep)%padStep)...)
}
