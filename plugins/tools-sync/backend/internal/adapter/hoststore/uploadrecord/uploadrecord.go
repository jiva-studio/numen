// Package uploadrecord holds the stored forms of the parts of an upload that have a shape of their own: the states of
// the hashes of its bytes.
package uploadrecord

import "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"

// Hashes is the stored form of the states of the hashes of the stored and the plain bytes of the parts of an upload
// done.
type Hashes struct {
	Stored      []byte `json:"stored"`
	Plain       []byte `json:"plain,omitempty"`
	PlainHashed int64  `json:"plainHashed,omitempty"`
	PlainTail   []byte `json:"plainTail,omitempty"`
}

// NewHashes returns the stored form of the hash states of an upload.
func NewHashes(entry transfer.UploadEntry) Hashes {
	return Hashes{Stored: entry.StoredHashState, Plain: entry.Plain.HashState, PlainHashed: entry.Plain.Hashed, PlainTail: entry.Plain.TailHash}
}

// GetPlainProgress returns how far the plain bytes are hashed.
func (h Hashes) GetPlainProgress() transfer.PlainProgress {
	return transfer.PlainProgress{HashState: h.Plain, Hashed: h.PlainHashed, TailHash: h.PlainTail}
}
