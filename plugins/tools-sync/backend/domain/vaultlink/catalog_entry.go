package vaultlink

import (
	"bytes"
	"errors"
	"fmt"
	"slices"

	"github.com/jiva-studio/numen/libs/shared/identity"
)

// Authors tells which signing keys may be the author of an entry at its position in a log of the account, and the
// boundary a log must reach for an entry of a revoked device to count.
type Authors interface {
	IsTrustedAt(signKey, log []byte, version uint64, entryID [32]byte) bool
	NewBoundaryPins(log []byte) identity.BoundaryPins
}

// ErrNoVault means there is no remote vault with the requested id.
var ErrNoVault = errors.New("the sync server has no such vault")

// ErrInvalidCatalog means the catalog of the server is not a signed, unbroken log of the devices of the account.
var ErrInvalidCatalog = errors.New("the catalog of the account is not valid")

// ErrUnknownRemoteVault means the account has no synced vault of the id.
var ErrUnknownRemoteVault = errors.New("the account has no such synced vault")

// ErrCatalogBusy means other devices appended to the catalog first, every time.
var ErrCatalogBusy = errors.New("the catalog changed on another device again and again")

var (
	errWrongVersion  = errors.New("the version does not follow the one before")
	errWrongPrevious = errors.New("the previous hash is not the id of the entry before")
	errBadSignature  = errors.New("the signature is not valid")
	errUnknownAuthor = errors.New("the author is not a device of the account")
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

// CheckCatalog checks the version, predecessor, signature and author of each entry. The author must be trusted at the
// position of the entry in the log of the id, and a catalog with an entry of a revoked device below its boundary must
// reach that boundary with the recorded hash.
func CheckCatalog(entries []*CatalogEntry, authors Authors, format CatalogFormat, logID []byte) error {
	var previous [32]byte
	pins := authors.NewBoundaryPins(logID)
	for i, entry := range entries {
		id, err := checkCatalogEntry(entry, uint64(i)+1, previous, authors, format, logID)
		if err == nil {
			err = pins.Pin(entry.AuthorKey, entry.Version, id)
		}
		if err != nil {
			return fmt.Errorf("%w: entry %d: %w", ErrInvalidCatalog, i+1, err)
		}
		previous = id
	}
	if err := pins.CheckReached(uint64(len(entries))); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidCatalog, err)
	}
	return nil
}

func checkCatalogEntry(entry *CatalogEntry, version uint64, previous [32]byte, authors Authors, format CatalogFormat, logID []byte) ([32]byte, error) {
	if err := format.CheckEntry(entry); err != nil {
		return [32]byte{}, err
	}
	id := format.GetEntryID(entry)
	proof := entryProof{
		version: entry.Version, previous: entry.PrevHash, author: entry.AuthorKey,
		signature: entry.Signature, message: format.GetEntryMessage(entry), log: logID, id: id,
	}
	return id, checkEntryProof(proof, version, previous, authors, format.VerifySignature)
}

type entryProof struct {
	version   uint64
	previous  []byte
	author    []byte
	signature []byte
	message   []byte
	log       []byte
	id        [32]byte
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
	if !authors.IsTrustedAt(proof.author, proof.log, proof.version, proof.id) {
		return errUnknownAuthor
	}
	return nil
}

// VaultUsage is the number of stored bytes of a remote vault.
type VaultUsage struct {
	VaultID   []byte
	UsedBytes uint64
}

// CatalogVault is a synced vault of the catalog with the body of its last entry.
type CatalogVault struct {
	VaultID []byte
	Body    CatalogBody
}

// CatalogAppend is an entry to append to the catalog: the synced vault it is about, whether it creates the vault, and
// its body.
type CatalogAppend struct {
	VaultID    []byte
	IsCreating bool
	Body       CatalogBody
}

// GetLastEntry returns the last entry of the synced vault, or nil when the catalog has none.
func GetLastEntry(entries []*CatalogEntry, remoteID []byte) *CatalogEntry {
	for _, entry := range slices.Backward(entries) {
		if bytes.Equal(entry.VaultID, remoteID) {
			return entry
		}
	}
	return nil
}
