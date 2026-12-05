package hoststore

import "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"

type feedCursorRecord struct {
	FeedID string `json:"feedId"`
	Seq    int64  `json:"seq"`
}

type sealedKeyRecord struct {
	Epoch  uint32 `json:"epoch"`
	Sealed []byte `json:"sealed"`
}

type recoveryRecord struct {
	Pending [][]byte `json:"pending"`
}

type removedRecord struct {
	FileID    []byte `json:"fileId"`
	Path      string `json:"path"`
	HeadRev   []byte `json:"headRev"`
	Version   uint64 `json:"version"`
	RemovedAt int64  `json:"removedAt,omitempty"`
}

type retiredRecord struct {
	FileID    []byte `json:"fileId"`
	Version   uint64 `json:"version"`
	RemovedAt int64  `json:"removedAt,omitempty"`
}

type seenRecord struct {
	RevID   []byte `json:"revId"`
	Version uint64 `json:"version"`
}

type shareRecord struct {
	ShareRootID   string                `json:"shareRootId"`
	OwnerRoot     []byte                `json:"ownerRoot"`
	OwnerChain    []byte                `json:"ownerChain"`
	SealedKeys    []byte                `json:"sealedKeys"`
	ServerVersion uint64                `json:"serverVersion"`
	HeadID        []byte                `json:"headId"`
	VaultID       []byte                `json:"vaultId"`
	Epoch         uint32                `json:"epoch"`
	KeyCommitment []byte                `json:"keyCommitment"`
	Name          string                `json:"name"`
	IsEnded       bool                  `json:"isEnded"`
	Seen          map[string]seenRecord `json:"seen,omitempty"`
}

type uploadFailureRecord struct {
	Path     string `json:"path"`
	Hash     string `json:"hash"`
	Reason   string `json:"reason"`
	FailedAt int64  `json:"failedAt"`
}

type linkRecord struct {
	Server         string                `json:"server"`
	RemoteVaultID  string                `json:"remoteVaultId"`
	SealedKey      []byte                `json:"sealedKey"`
	LaterKeys      []sealedKeyRecord     `json:"laterKeys,omitempty"`
	CatalogName    string                `json:"catalogName"`
	ServerSeq      uint64                `json:"serverSeq"`
	HighSeq        uint64                `json:"highSeq,omitempty"`
	FeedCursor     feedCursorRecord      `json:"feedCursor"`
	RestoreEpochID []byte                `json:"restoreEpochId,omitempty"`
	Recovery       *recoveryRecord       `json:"recovery,omitempty"`
	Removed        []removedRecord       `json:"removed,omitempty"`
	Retired        []retiredRecord       `json:"retired,omitempty"`
	Kind           string                `json:"kind,omitempty"`
	Received       *shareRecord          `json:"received,omitempty"`
	UploadFailures []uploadFailureRecord `json:"uploadFailures,omitempty"`
}

func mapSlice[From, To any](from []From, convert func(From) To) []To {
	if from == nil {
		return nil
	}
	to := make([]To, len(from))
	for i, one := range from {
		to[i] = convert(one)
	}
	return to
}

func toLinkRecord(link vaultlink.Link) linkRecord {
	record := linkRecord{
		Server: link.Server, RemoteVaultID: link.RemoteVaultID, SealedKey: link.SealedKey, LaterKeys: mapSlice(link.LaterKeys, toSealedKeyRecord),
		CatalogName: link.CatalogName, ServerSeq: link.ServerSeq, HighSeq: link.HighSeq,
		FeedCursor:     feedCursorRecord{FeedID: link.FeedCursor.FeedID, Seq: link.FeedCursor.Seq},
		RestoreEpochID: link.RestoreEpochID, Recovery: nil, Removed: mapSlice(link.Removed, toRemovedRecord),
		Retired: mapSlice(link.Retired, toRetiredRecord), Kind: link.Kind, Received: nil,
		UploadFailures: mapSlice(link.UploadFailures, toUploadFailureRecord),
	}
	if link.Recovery != nil {
		record.Recovery = &recoveryRecord{Pending: link.Recovery.Pending}
	}
	if link.Received != nil {
		received := toShareRecord(*link.Received)
		record.Received = &received
	}
	return record
}

func fromLinkRecord(record linkRecord) vaultlink.Link {
	link := vaultlink.Link{
		Server: record.Server, RemoteVaultID: record.RemoteVaultID, SealedKey: record.SealedKey, LaterKeys: mapSlice(record.LaterKeys, fromSealedKeyRecord),
		CatalogName: record.CatalogName, ServerSeq: record.ServerSeq, HighSeq: record.HighSeq,
		FeedCursor:     vaultlink.FeedCursor{FeedID: record.FeedCursor.FeedID, Seq: record.FeedCursor.Seq},
		RestoreEpochID: record.RestoreEpochID, Recovery: nil, Removed: mapSlice(record.Removed, fromRemovedRecord),
		Retired: mapSlice(record.Retired, fromRetiredRecord), Kind: record.Kind, Received: nil,
		UploadFailures: mapSlice(record.UploadFailures, fromUploadFailureRecord),
	}
	if record.Recovery != nil {
		link.Recovery = &vaultlink.RecoveryProgress{Pending: record.Recovery.Pending}
	}
	if record.Received != nil {
		received := fromShareRecord(*record.Received)
		link.Received = &received
	}
	return link
}

func toSealedKeyRecord(key vaultlink.SealedKey) sealedKeyRecord {
	return sealedKeyRecord{Epoch: key.Epoch, Sealed: key.Sealed}
}

func fromSealedKeyRecord(record sealedKeyRecord) vaultlink.SealedKey {
	return vaultlink.SealedKey{Epoch: record.Epoch, Sealed: record.Sealed}
}

func toRemovedRecord(file vaultlink.RemovedFile) removedRecord {
	return removedRecord{FileID: file.FileID, Path: file.Path, HeadRev: file.HeadRev, Version: file.Version, RemovedAt: file.RemovedAt}
}

func fromRemovedRecord(record removedRecord) vaultlink.RemovedFile {
	return vaultlink.RemovedFile{FileID: record.FileID, Path: record.Path, HeadRev: record.HeadRev, Version: record.Version, RemovedAt: record.RemovedAt}
}

func toRetiredRecord(file vaultlink.RetiredFile) retiredRecord {
	return retiredRecord{FileID: file.FileID, Version: file.Version, RemovedAt: file.RemovedAt}
}

func fromRetiredRecord(record retiredRecord) vaultlink.RetiredFile {
	return vaultlink.RetiredFile{FileID: record.FileID, Version: record.Version, RemovedAt: record.RemovedAt}
}

func toUploadFailureRecord(failure vaultlink.UploadFailure) uploadFailureRecord {
	return uploadFailureRecord{Path: failure.Path, Hash: failure.Hash, Reason: failure.Reason, FailedAt: failure.FailedAt}
}

func fromUploadFailureRecord(record uploadFailureRecord) vaultlink.UploadFailure {
	return vaultlink.UploadFailure{Path: record.Path, Hash: record.Hash, Reason: record.Reason, FailedAt: record.FailedAt}
}

func toShareRecord(share vaultlink.ShareRecord) shareRecord {
	var seen map[string]seenRecord
	if share.Seen != nil {
		seen = make(map[string]seenRecord, len(share.Seen))
	}
	for fileID, revision := range share.Seen {
		seen[fileID] = seenRecord{RevID: revision.RevID, Version: revision.Version}
	}
	return shareRecord{
		ShareRootID: share.ShareRootID, OwnerRoot: share.OwnerRoot, OwnerChain: share.OwnerChain, SealedKeys: share.SealedKeys,
		ServerVersion: share.ServerVersion, HeadID: share.HeadID, VaultID: share.VaultID, Epoch: share.Epoch, KeyCommitment: share.KeyCommitment,
		Name: share.Name, IsEnded: share.IsEnded, Seen: seen,
	}
}

func fromShareRecord(record shareRecord) vaultlink.ShareRecord {
	var seen map[string]vaultlink.SeenRevision
	if record.Seen != nil {
		seen = make(map[string]vaultlink.SeenRevision, len(record.Seen))
	}
	for fileID, revision := range record.Seen {
		seen[fileID] = vaultlink.SeenRevision{RevID: revision.RevID, Version: revision.Version}
	}
	return vaultlink.ShareRecord{
		ShareRootID: record.ShareRootID, OwnerRoot: record.OwnerRoot, OwnerChain: record.OwnerChain, SealedKeys: record.SealedKeys,
		ServerVersion: record.ServerVersion, HeadID: record.HeadID, VaultID: record.VaultID, Epoch: record.Epoch, KeyCommitment: record.KeyCommitment,
		Name: record.Name, IsEnded: record.IsEnded, Seen: seen,
	}
}
