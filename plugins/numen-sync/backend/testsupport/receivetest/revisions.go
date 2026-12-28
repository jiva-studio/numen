package receivetest

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
)

// RevisionFormat is the format of the revisions of a synced vault, with signatures made by Sign; it records the pages it checks.
type RevisionFormat struct {
	CheckPages []int
}

func (f *RevisionFormat) CheckRevision(rev *note.Revision) error {
	if rev == nil {
		return errors.New("nil revision")
	}
	return nil
}

func (f *RevisionFormat) GetRevisionID(rev *note.Revision) [32]byte {
	return sha256.Sum256(append(f.GetRevisionMessage(rev), rev.AuthorKey...))
}

func (f *RevisionFormat) GetRevisionMessage(rev *note.Revision) []byte {
	buf := bytes.Join([][]byte{rev.VaultID, rev.FileID, rev.ParentID, rev.BlobID, rev.BlobHash, rev.EncryptedMeta, rev.ShareRootID}, []byte{0})
	buf = binary.BigEndian.AppendUint32(buf, rev.Epoch)
	buf = binary.BigEndian.AppendUint64(buf, rev.BlobSize)
	return binary.BigEndian.AppendUint64(buf, rev.FileVersion)
}

func (f *RevisionFormat) CheckPage(pages int, since, next uint64, hasMore bool) error {
	f.CheckPages = append(f.CheckPages, pages)
	if hasMore && next <= since {
		return note.ErrPageStuck
	}
	return nil
}

func (f *RevisionFormat) VerifySignature(key, signature, message []byte) bool {
	return bytes.Equal(signature, Sign(key, message))
}

// Store signs the revision for its author and returns it as the server stores it.
func (f *RevisionFormat) Store(rev *note.Revision, seq uint64) *note.StoredRevision {
	rev.Signature = Sign(rev.AuthorKey, f.GetRevisionMessage(rev))
	id := f.GetRevisionID(rev)
	return &note.StoredRevision{Revision: rev, ID: id[:], Seq: seq}
}

// Revisions serves the pages one after another, then empty pages, or fails with Err. It records the position of each read.
type Revisions struct {
	Pages  []note.RevisionPage
	Err    error
	Sinces []uint64
}

func (f *Revisions) GetPage(_ context.Context, _ []byte, since uint64, _ uint32) (note.RevisionPage, error) {
	f.Sinces = append(f.Sinces, since)
	if f.Err != nil {
		return note.RevisionPage{}, f.Err
	}
	if len(f.Sinces) > len(f.Pages) {
		return note.RevisionPage{Changes: nil, NextSeq: since, HasMore: false, HeadSeq: 0, IsReset: false, RestoreEpochID: nil}, nil
	}
	return f.Pages[len(f.Sinces)-1], nil
}

// Chain is the chain of the account the server stores, or Err.
type Chain struct {
	Bytes []byte
	Err   error
}

func (f *Chain) GetAccountChain(_ context.Context) ([]byte, error) { return f.Bytes, f.Err }

func (f *Chain) SendAccountChain(_ context.Context) error { return nil }
