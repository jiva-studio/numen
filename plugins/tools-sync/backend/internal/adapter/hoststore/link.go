package hoststore

import (
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/hoststore/linkrecord"
)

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
	FeedCursor     linkrecord.Cursor     `json:"feedCursor"`
	RestoreEpochID []byte                `json:"restoreEpochId,omitempty"`
	Recovery       *recoveryRecord       `json:"recovery,omitempty"`
	Removed        []removedRecord       `json:"removed,omitempty"`
	Retired        []retiredRecord       `json:"retired,omitempty"`
	Kind           string                `json:"kind,omitempty"`
	Received       *linkrecord.Share     `json:"received,omitempty"`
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
		FeedCursor:     linkrecord.NewCursor(link.FeedCursor),
		RestoreEpochID: link.RestoreEpochID, Recovery: nil, Removed: mapSlice(link.Removed, toRemovedRecord),
		Retired: mapSlice(link.Retired, toRetiredRecord), Kind: link.Kind, Received: nil,
		UploadFailures: mapSlice(link.UploadFailures, toUploadFailureRecord),
	}
	if link.Recovery != nil {
		record.Recovery = &recoveryRecord{Pending: link.Recovery.Pending}
	}
	if link.Received != nil {
		received := linkrecord.NewShare(*link.Received)
		record.Received = &received
	}
	return record
}

func fromLinkRecord(record linkRecord) vaultlink.Link {
	link := vaultlink.Link{
		Server: record.Server, RemoteVaultID: record.RemoteVaultID, SealedKey: record.SealedKey, LaterKeys: mapSlice(record.LaterKeys, fromSealedKeyRecord),
		CatalogName: record.CatalogName, ServerSeq: record.ServerSeq, HighSeq: record.HighSeq,
		FeedCursor:     record.FeedCursor.GetFeedCursor(),
		RestoreEpochID: record.RestoreEpochID, Recovery: nil, Removed: mapSlice(record.Removed, fromRemovedRecord),
		Retired: mapSlice(record.Retired, fromRetiredRecord), Kind: record.Kind, Received: nil,
		UploadFailures: mapSlice(record.UploadFailures, fromUploadFailureRecord),
	}
	if record.Recovery != nil {
		link.Recovery = &vaultlink.RecoveryProgress{Pending: record.Recovery.Pending}
	}
	if record.Received != nil {
		received := record.Received.GetShareRecord()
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

