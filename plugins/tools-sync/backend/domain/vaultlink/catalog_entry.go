package vaultlink

import (
	"bytes"
	"fmt"
)

// CatalogEntry is one signed addition to the account's catalog. The journal keeps the server's encoding.
type CatalogEntry struct {
	Version         uint64
	PrevHash        []byte
	VaultID         []byte
	IsCreatingVault bool
	AuthorKey       []byte
	Signature       []byte
	EncryptedBody   []byte
	StoredBytes     []byte
}

// CatalogFormat supplies the canonical representation of a signed catalog entry.
type CatalogFormat interface {
	CheckEntry(entry *CatalogEntry) error
	GetEntryID(entry *CatalogEntry) [32]byte
	GetEntryMessage(entry *CatalogEntry) []byte
	EncodeEntry(entry *CatalogEntry) ([]byte, error)
	VerifySignature(key, signature, message []byte) bool
}

// CheckCatalog checks the version, predecessor, signature and author of each entry.
func CheckCatalog(entries []*CatalogEntry, authors Authors, format CatalogFormat) error {
	var previous [32]byte
	for i, entry := range entries {
		err := format.CheckEntry(entry)
		if err == nil {
			proof := entryProof{
				version: entry.Version, previous: entry.PrevHash, author: entry.AuthorKey,
				signature: entry.Signature, message: format.GetEntryMessage(entry),
			}
			err = checkEntryProof(proof, uint64(i)+1, previous, authors, format.VerifySignature)
		}
		if err != nil {
			return fmt.Errorf("%w: entry %d: %w", ErrInvalidCatalog, i+1, err)
		}
		previous = format.GetEntryID(entry)
	}
	return nil
}

type entryProof struct {
	version   uint64
	previous  []byte
	author    []byte
	signature []byte
	message   []byte
}

func checkEntryProof(proof entryProof, version uint64, previous [32]byte, authors Authors, verify func([]byte, []byte, []byte) bool) error {
	if proof.version != version {
		return errWrongVersion
	}
	if version > 1 && !bytes.Equal(proof.previous, previous[:]) {
		return errWrongPrevious
	}
	if len(proof.signature) != 64 || !verify(proof.author, proof.signature, proof.message) {
		return errBadSignature
	}
	if !authors.IsTrusted(proof.author) {
		return errUnknownAuthor
	}
	return nil
}

// VaultUsage is the number of stored bytes of a remote vault.
type VaultUsage struct {
	VaultID   []byte
	UsedBytes uint64
}

// JournalFormat stores catalog entries and reads them back from the local journal.
type JournalFormat interface {
	EncodeEntry(entry *CatalogEntry) ([]byte, error)
	DecodeEntry(stored []byte) (*CatalogEntry, error)
}
