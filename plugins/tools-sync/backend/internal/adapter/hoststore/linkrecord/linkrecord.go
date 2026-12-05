// Package linkrecord holds the stored forms of the parts of a link that have a shape of their own: the place in the file
// change feed and the share a received vault belongs to.
package linkrecord

import "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"

// Cursor is the stored form of the place in the file change feed.
type Cursor struct {
	FeedID string `json:"feedId"`
	Seq    int64  `json:"seq"`
}

// NewCursor returns the stored form of the cursor.
func NewCursor(cursor vaultlink.FeedCursor) Cursor {
	return Cursor{FeedID: cursor.FeedID, Seq: cursor.Seq}
}

// GetFeedCursor returns the cursor the record stores.
func (c Cursor) GetFeedCursor() vaultlink.FeedCursor {
	return vaultlink.FeedCursor{FeedID: c.FeedID, Seq: c.Seq}
}

type revisionRecord struct {
	RevID   []byte `json:"revId"`
	Version uint64 `json:"version"`
}

// Share is the stored form of what a received vault knows of its share.
type Share struct {
	ShareRootID   string                    `json:"shareRootId"`
	OwnerRoot     []byte                    `json:"ownerRoot"`
	OwnerChain    []byte                    `json:"ownerChain"`
	SealedKeys    []byte                    `json:"sealedKeys"`
	ServerVersion uint64                    `json:"serverVersion"`
	HeadID        []byte                    `json:"headId"`
	VaultID       []byte                    `json:"vaultId"`
	Epoch         uint32                    `json:"epoch"`
	KeyCommitment []byte                    `json:"keyCommitment"`
	Name          string                    `json:"name"`
	IsEnded       bool                      `json:"isEnded"`
	Seen          map[string]revisionRecord `json:"seen,omitempty"`
}

// NewShare returns the stored form of the share record.
func NewShare(record vaultlink.ShareRecord) Share {
	var revisions map[string]revisionRecord
	if record.Seen != nil {
		revisions = make(map[string]revisionRecord, len(record.Seen))
	}
	for fileID, revision := range record.Seen {
		revisions[fileID] = revisionRecord{RevID: revision.RevID, Version: revision.Version}
	}
	return Share{
		ShareRootID: record.ShareRootID, OwnerRoot: record.OwnerRoot, OwnerChain: record.OwnerChain, SealedKeys: record.SealedKeys,
		ServerVersion: record.ServerVersion, HeadID: record.HeadID, VaultID: record.VaultID, Epoch: record.Epoch, KeyCommitment: record.KeyCommitment,
		Name: record.Name, IsEnded: record.IsEnded, Seen: revisions,
	}
}

// GetShareRecord returns the share record the stored form holds.
func (s Share) GetShareRecord() vaultlink.ShareRecord {
	var revisions map[string]vaultlink.SeenRevision
	if s.Seen != nil {
		revisions = make(map[string]vaultlink.SeenRevision, len(s.Seen))
	}
	for fileID, revision := range s.Seen {
		revisions[fileID] = vaultlink.SeenRevision{RevID: revision.RevID, Version: revision.Version}
	}
	return vaultlink.ShareRecord{
		ShareRootID: s.ShareRootID, OwnerRoot: s.OwnerRoot, OwnerChain: s.OwnerChain, SealedKeys: s.SealedKeys,
		ServerVersion: s.ServerVersion, HeadID: s.HeadID, VaultID: s.VaultID, Epoch: s.Epoch, KeyCommitment: s.KeyCommitment,
		Name: s.Name, IsEnded: s.IsEnded, Seen: revisions,
	}
}
