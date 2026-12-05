package hoststore

import (
	"context"
	"errors"
	"fmt"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
)

const (
	uploadsFile    = "uploads.json"
	downloadsFile  = "downloads.json"
	pendingFile    = "pending-deletions.json"
	answerFile     = "answer-deletions.json"
	absencesFile   = "absences.json"
	unrestoredFile = "unrestored.json"
)

type uploadsDocument struct {
	Uploads []uploadRecord `json:"uploads"`
}

type downloadsDocument struct {
	Downloads []downloadRecord `json:"downloads"`
}

type unrestoredRecord struct {
	FileID        []byte `json:"fileId"`
	Path          string `json:"path"`
	HeadRev       []byte `json:"headRev"`
	RecordedAt    int64  `json:"recordedAt"`
	ServerRev     []byte `json:"serverRev"`
	ServerVersion uint64 `json:"serverVersion"`
}

type unrestoredDocument struct {
	Files []unrestoredRecord `json:"files"`
}

func toUnrestoredRecords(files []restore.UnrestoredFile) []unrestoredRecord {
	if files == nil {
		return nil
	}
	records := make([]unrestoredRecord, len(files))
	for i, file := range files {
		records[i] = unrestoredRecord{
			FileID: file.FileID, Path: file.Path, HeadRev: file.HeadRev, RecordedAt: file.RecordedAt,
			ServerRev: file.ServerRev, ServerVersion: file.ServerVersion,
		}
	}
	return records
}

func fromUnrestoredRecords(records []unrestoredRecord) []restore.UnrestoredFile {
	if records == nil {
		return nil
	}
	files := make([]restore.UnrestoredFile, len(records))
	for i, record := range records {
		files[i] = restore.UnrestoredFile{
			FileID: record.FileID, Path: record.Path, HeadRev: record.HeadRev, RecordedAt: record.RecordedAt,
			ServerRev: record.ServerRev, ServerVersion: record.ServerVersion,
		}
	}
	return files
}

func (s *Links) ReadUploads(ctx context.Context, id domain.VaultID) ([]transfer.UploadEntry, error) {
	var document uploadsDocument
	if _, err := s.state.read(ctx, id, uploadsFile, &document); err != nil {
		return nil, err
	}
	return mapSlice(document.Uploads, fromUploadRecord), nil
}

// WriteUploads replaces the uploads of the vault that are not finished.
func (s *Links) WriteUploads(ctx context.Context, id domain.VaultID, entries []transfer.UploadEntry) error {
	return s.state.write(ctx, id, uploadsFile, uploadsDocument{Uploads: mapSlice(entries, toUploadRecord)})
}

func (s *Links) ReadDownloads(ctx context.Context, id domain.VaultID) ([]transfer.DownloadEntry, error) {
	var document downloadsDocument
	if _, err := s.state.read(ctx, id, downloadsFile, &document); err != nil {
		return nil, err
	}
	return mapSlice(document.Downloads, fromDownloadRecord), nil
}

// WriteDownloads replaces the downloads of the vault that are not finished.
func (s *Links) WriteDownloads(ctx context.Context, id domain.VaultID, entries []transfer.DownloadEntry) error {
	return s.state.write(ctx, id, downloadsFile, downloadsDocument{Downloads: mapSlice(entries, toDownloadRecord)})
}

// ReadUnrestoredFiles returns the files of the vault a recovery could not bring back.
func (s *Links) ReadUnrestoredFiles(ctx context.Context, id domain.VaultID) ([]restore.UnrestoredFile, error) {
	var document unrestoredDocument
	if _, err := s.state.read(ctx, id, unrestoredFile, &document); err != nil {
		return nil, err
	}
	return fromUnrestoredRecords(document.Files), nil
}

// WriteUnrestoredFiles replaces the files of the vault a recovery could not bring back.
func (s *Links) WriteUnrestoredFiles(ctx context.Context, id domain.VaultID, files []restore.UnrestoredFile) error {
	return s.state.write(ctx, id, unrestoredFile, unrestoredDocument{Files: toUnrestoredRecords(files)})
}

func (s *State) delete(ctx context.Context, id domain.VaultID, name string) error {
	files := s.getVault(id)
	files.mu.Lock()
	defer files.mu.Unlock()
	delete(files.digests, name)
	if err := s.host.Store(id).Delete(ctx, name); err != nil && !errors.Is(err, host.ErrNotExist) {
		return fmt.Errorf("delete %s: %w", name, err)
	}
	return nil
}
