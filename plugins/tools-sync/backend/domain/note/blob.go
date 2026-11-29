package note

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
)

// ErrCorruptBlob means a blob the server sent is not the one its revision names, or does not open.
var ErrCorruptBlob = errors.New("the blob of a revision is damaged")

// OpenStoredBlob checks the stored bytes and the content opened under the revision key.
func OpenStoredBlob(meta Meta, fileID, blobHash, blob []byte, open func(key [32]byte, fileID [16]byte, stored []byte) ([]byte, error)) ([]byte, error) {
	sum := sha256.Sum256(blob)
	if !bytes.Equal(sum[:], blobHash) {
		return nil, fmt.Errorf("%w: its hash differs", ErrCorruptBlob)
	}
	plain, err := open([32]byte(meta.Key), [16]byte(fileID), blob)
	if err != nil || Hash(plain) != meta.Hash {
		return nil, fmt.Errorf("%w: it does not open to the note", ErrCorruptBlob)
	}
	return plain, nil
}
