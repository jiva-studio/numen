package hoststore

import (
	"time"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/hoststore/uploadrecord"
)

type fileRecord struct {
	FileID     []byte `json:"fileId"`
	Path       string `json:"path"`
	BaseHash   string `json:"baseHash"`
	HeadRev    []byte `json:"headRev"`
	Size       int64  `json:"size"`
	ModifiedAt int64  `json:"mtime"`
	Kind       string `json:"kind"`
	BlobID     []byte `json:"blobId"`
	BlobHash   []byte `json:"blobHash"`
	BlobSize   uint64 `json:"blobSize"`
	SealedKey  []byte `json:"revKey"`
	Version    uint64 `json:"version"`
	SentHash   string `json:"sentHash,omitempty"`
}

type recordsDocument struct {
	Files []fileRecord `json:"files"`
}

type uploadRecord struct {
	Version    int                 `json:"version,omitempty"`
	FileID     []byte              `json:"fileId"`
	Path       string              `json:"path"`
	PlainSize  int64               `json:"plainSize"`
	PlainHash  string              `json:"plainHash"`
	MTime      int64               `json:"mtime"`
	ParentRev  []byte              `json:"parentRev"`
	BlobID     []byte              `json:"blobId"`
	PartSize   int64               `json:"partSize"`
	PartCount  int                 `json:"partCount"`
	StoredSize int64               `json:"storedSize"`
	Salt       []byte              `json:"salt"`
	SealedKey  []byte              `json:"sealedKey"`
	PartsDone  int                 `json:"partsDone"`
	Hashes     uploadrecord.Hashes `json:"hashes"`
}

type downloadRecord struct {
	FileID          []byte `json:"fileId"`
	Path            string `json:"path"`
	BlobID          []byte `json:"blobId"`
	Header          []byte `json:"header"`
	NextChunk       uint64 `json:"nextChunk"`
	StoredHashState []byte `json:"storedHashState"`
	StagedName      string `json:"stagedName"`
	MetaHash        string `json:"metaHash"`
	HeadRev         []byte `json:"headRev"`
}

type removalRecord struct {
	FileID   []byte `json:"fileId"`
	Path     string `json:"path"`
	BaseHash string `json:"baseHash"`
	RevID    []byte `json:"revId"`
}

type pausedRecord struct {
	ID        string          `json:"id"`
	Direction string          `json:"direction"`
	Files     []removalRecord `json:"files"`
	Tracked   int             `json:"tracked"`
	CreatedAt time.Time       `json:"createdAt"`
	Answer    *answerRecord   `json:"answer"`
}

type answerRecord struct {
	Choice  string    `json:"choice"`
	GivenAt time.Time `json:"givenAt"`
}

func toFileRecord(record transfer.FileRecord) fileRecord {
	return fileRecord{
		FileID: record.FileID, Path: record.Path, BaseHash: record.BaseHash, HeadRev: record.HeadRev, Size: record.Size, ModifiedAt: record.ModifiedAt,
		Kind: record.Kind, BlobID: record.BlobID, BlobHash: record.BlobHash, BlobSize: record.BlobSize, SealedKey: record.SealedKey, Version: record.Version,
		SentHash: record.SentHash,
	}
}

func fromFileRecord(record fileRecord) transfer.FileRecord {
	return transfer.FileRecord{
		FileID: record.FileID, Path: record.Path, BaseHash: record.BaseHash, HeadRev: record.HeadRev, Size: record.Size, ModifiedAt: record.ModifiedAt,
		Kind: record.Kind, BlobID: record.BlobID, BlobHash: record.BlobHash, BlobSize: record.BlobSize, SealedKey: record.SealedKey, Version: record.Version,
		SentHash: record.SentHash,
	}
}

func toUploadRecord(entry transfer.UploadEntry) uploadRecord {
	return uploadRecord{
		Version: entry.Version, FileID: entry.FileID, Path: entry.Path, PlainSize: entry.PlainSize, PlainHash: entry.PlainHash, MTime: entry.MTime,
		ParentRev: entry.ParentRev, BlobID: entry.BlobID, PartSize: entry.PartSize, PartCount: entry.PartCount, StoredSize: entry.StoredSize, Salt: entry.Salt,
		SealedKey: entry.SealedKey, PartsDone: entry.PartsDone,
		Hashes: uploadrecord.NewHashes(entry),
	}
}

func fromUploadRecord(record uploadRecord) transfer.UploadEntry {
	return transfer.UploadEntry{
		Version: record.Version, FileID: record.FileID, Path: record.Path, PlainSize: record.PlainSize, PlainHash: record.PlainHash, MTime: record.MTime,
		ParentRev: record.ParentRev, BlobID: record.BlobID, PartSize: record.PartSize, PartCount: record.PartCount, StoredSize: record.StoredSize, Salt: record.Salt,
		SealedKey: record.SealedKey, PartsDone: record.PartsDone, StoredHashState: record.Hashes.Stored,
		Plain: record.Hashes.GetPlainProgress(),
	}
}

func toDownloadRecord(entry transfer.DownloadEntry) downloadRecord {
	return downloadRecord{
		FileID: entry.FileID, Path: entry.Path, BlobID: entry.BlobID, Header: entry.Header, NextChunk: entry.NextChunk, StoredHashState: entry.StoredHashState,
		StagedName: entry.StagedName, MetaHash: entry.MetaHash, HeadRev: entry.HeadRev,
	}
}

func fromDownloadRecord(record downloadRecord) transfer.DownloadEntry {
	return transfer.DownloadEntry{
		FileID: record.FileID, Path: record.Path, BlobID: record.BlobID, Header: record.Header, NextChunk: record.NextChunk, StoredHashState: record.StoredHashState,
		StagedName: record.StagedName, MetaHash: record.MetaHash, HeadRev: record.HeadRev,
	}
}

func toRemovalRecord(removal transfer.Removal) removalRecord {
	return removalRecord{FileID: removal.FileID, Path: removal.Path, BaseHash: removal.BaseHash, RevID: removal.RevID}
}

func fromRemovalRecord(record removalRecord) transfer.Removal {
	return transfer.Removal{FileID: record.FileID, Path: record.Path, BaseHash: record.BaseHash, RevID: record.RevID}
}

func toPausedRecord(paused transfer.PausedRemovals) pausedRecord {
	var answer *answerRecord
	if paused.Answer != nil {
		answer = &answerRecord{Choice: string(paused.Answer.Choice), GivenAt: paused.Answer.GivenAt}
	}
	return pausedRecord{
		ID: paused.ID, Direction: string(paused.Direction), Files: mapSlice(paused.Files, toRemovalRecord), Tracked: paused.Tracked, CreatedAt: paused.CreatedAt,
		Answer: answer,
	}
}

func fromPausedRecord(record pausedRecord) transfer.PausedRemovals {
	var answer *transfer.Answer
	if record.Answer != nil {
		answer = &transfer.Answer{Choice: transfer.Choice(record.Answer.Choice), GivenAt: record.Answer.GivenAt}
	}
	return transfer.PausedRemovals{
		ID: record.ID, Direction: transfer.Direction(record.Direction), Files: mapSlice(record.Files, fromRemovalRecord), Tracked: record.Tracked,
		CreatedAt: record.CreatedAt, Answer: answer,
	}
}
