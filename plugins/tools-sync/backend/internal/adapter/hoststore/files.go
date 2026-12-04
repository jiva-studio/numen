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
	Uploads []transfer.UploadEntry `json:"uploads"`
}

type downloadsDocument struct {
	Downloads []transfer.DownloadEntry `json:"downloads"`
}

type unrestoredDocument struct {
	Files []restore.UnrestoredFile `json:"files"`
}

func (s *Links) ReadUploads(ctx context.Context, id domain.VaultID) ([]transfer.UploadEntry, error) {
	var document uploadsDocument
	_, err := s.state.read(ctx, id, uploadsFile, &document)
	return document.Uploads, err
}

// WriteUploads replaces the uploads of the vault that are not finished.
func (s *Links) WriteUploads(ctx context.Context, id domain.VaultID, entries []transfer.UploadEntry) error {
	return s.state.write(ctx, id, uploadsFile, uploadsDocument{Uploads: entries})
}

func (s *Links) ReadDownloads(ctx context.Context, id domain.VaultID) ([]transfer.DownloadEntry, error) {
	var document downloadsDocument
	_, err := s.state.read(ctx, id, downloadsFile, &document)
	return document.Downloads, err
}

// WriteDownloads replaces the downloads of the vault that are not finished.
func (s *Links) WriteDownloads(ctx context.Context, id domain.VaultID, entries []transfer.DownloadEntry) error {
	return s.state.write(ctx, id, downloadsFile, downloadsDocument{Downloads: entries})
}

// ReadUnrestoredFiles returns the files of the vault a recovery could not bring back.
func (s *Links) ReadUnrestoredFiles(ctx context.Context, id domain.VaultID) ([]restore.UnrestoredFile, error) {
	var document unrestoredDocument
	_, err := s.state.read(ctx, id, unrestoredFile, &document)
	return document.Files, err
}

// WriteUnrestoredFiles replaces the files of the vault a recovery could not bring back.
func (s *Links) WriteUnrestoredFiles(ctx context.Context, id domain.VaultID, files []restore.UnrestoredFile) error {
	return s.state.write(ctx, id, unrestoredFile, unrestoredDocument{Files: files})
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
