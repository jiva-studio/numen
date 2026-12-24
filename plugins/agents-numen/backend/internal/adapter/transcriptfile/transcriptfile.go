// Package transcriptfile keeps the transcript of each conversation in a file of its own, in the data folder the host
// grants the plugin. The windows of two applications may run the plugin over one folder at the same time.
package transcriptfile

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"github.com/jiva-studio/numen/plugins/agents-numen/backend/conversation"
)

const (
	folderName = "conversations"
	fileMode   = 0o600
	dirMode    = 0o700
)

// Folder is the folder of the transcripts. The time of a file is when the last turn of its conversation ended.
type Folder struct {
	getDir      func() (string, error)
	reportError func(error)
	memory      *memoryMarkers
}

// New opens nothing: getDir returns the data folder of the plugin and is called at each use. Where it returns none,
// nothing is kept. reportError receives every failure of the folder.
func New(getDir func() (string, error), reportError func(error)) Folder {
	return Folder{getDir: getDir, reportError: reportError, memory: newMemoryMarkers()}
}

// LogError logs a failure of the folder: the conversation continues from memory until the plugin stops.
func LogError(err error) {
	slog.Warn("the folder of the conversations failed", "error", err)
}

// Read returns the transcript kept for the conversation and when it was last used, and no messages where none is kept.
func (f Folder) Read(id conversation.TranscriptKey) ([]conversation.Message, time.Time) {
	messages, usedAt, err := f.read(id)
	if err != nil {
		f.reportError(err)
		return nil, time.Time{}
	}
	return messages, usedAt
}

func (f Folder) read(id conversation.TranscriptKey) ([]conversation.Message, time.Time, error) {
	if err := f.checkGeneration(id); err != nil {
		return nil, time.Time{}, err
	}
	folder, isGranted := f.getPath()
	if !isGranted {
		return nil, time.Time{}, nil
	}
	path := filepath.Join(folder, getFileName(id))
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, time.Time{}, nil
	}
	if err != nil {
		return nil, time.Time{}, fmt.Errorf("read a transcript: %w", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, time.Time{}, fmt.Errorf("read a transcript: %w", err)
	}
	var stored []storedMessage
	if err := json.Unmarshal(data, &stored); err != nil {
		return nil, time.Time{}, fmt.Errorf("read a transcript: %w", err)
	}
	return readDocument(stored), info.ModTime(), nil
}

// Write keeps the transcript of the conversation, whole, as last used at usedAt.
func (f Folder) Write(id conversation.TranscriptKey, messages []conversation.Message, usedAt time.Time) {
	if err := f.write(id, messages, usedAt); err != nil {
		f.reportError(err)
	}
}

func (f Folder) write(id conversation.TranscriptKey, messages []conversation.Message, usedAt time.Time) error {
	if id.VaultID != "" {
		return f.withVaultLock(id.VaultID, func(markers string) error {
			if markers == "" {
				return f.checkGeneration(id)
			}
			return f.writeTranscript(id, messages, usedAt)
		})
	}
	return f.writeTranscript(id, messages, usedAt)
}

func (f Folder) writeTranscript(id conversation.TranscriptKey, messages []conversation.Message, usedAt time.Time) error {
	if err := f.checkGeneration(id); err != nil {
		return err
	}
	folder, isGranted := f.getPath()
	if !isGranted {
		return nil
	}
	data, err := json.Marshal(createDocument(messages))
	if err != nil {
		return fmt.Errorf("write a transcript: %w", err)
	}
	if err := os.MkdirAll(folder, dirMode); err != nil {
		return fmt.Errorf("write a transcript: %w", err)
	}
	path := filepath.Join(folder, getFileName(id))
	temporary := path + ".tmp"
	if err := replaceFile(temporary, path, data, usedAt); err != nil {
		return errors.Join(fmt.Errorf("write a transcript: %w", err), removeFile(temporary))
	}
	if err := f.checkGeneration(id); err != nil {
		return errors.Join(err, removeFile(path))
	}
	return nil
}

func replaceFile(temporary, path string, data []byte, usedAt time.Time) error {
	if err := os.WriteFile(temporary, data, fileMode); err != nil {
		return err
	}
	if err := os.Chtimes(temporary, usedAt, usedAt); err != nil {
		return err
	}
	return os.Rename(temporary, path)
}

// Prune deletes the transcripts last used at usedUntil or before, and the ones used longest ago past limit.
func (f Folder) Prune(usedUntil time.Time, limit int) {
	if err := f.prune(usedUntil, limit); err != nil {
		f.reportError(err)
	}
}

func (f Folder) prune(usedUntil time.Time, limit int) error {
	folder, isGranted := f.getPath()
	if !isGranted {
		return nil
	}
	entries, err := os.ReadDir(folder)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("prune the transcripts: %w", err)
	}
	var kept []fs.FileInfo
	var failures []error
	for _, entry := range entries {
		info, err := entry.Info()
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			failures = append(failures, err)
		case !info.ModTime().After(usedUntil):
			failures = append(failures, removeFile(filepath.Join(folder, info.Name())))
		default:
			kept = append(kept, info)
		}
	}
	slices.SortFunc(kept, func(a, b fs.FileInfo) int { return b.ModTime().Compare(a.ModTime()) })
	for _, info := range kept[min(limit, len(kept)):] {
		failures = append(failures, removeFile(filepath.Join(folder, info.Name())))
	}
	if err := errors.Join(failures...); err != nil {
		return fmt.Errorf("prune the transcripts: %w", err)
	}
	return nil
}

func removeFile(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func (f Folder) getPath() (string, bool) {
	dir, err := f.getDir()
	if err != nil || dir == "" {
		return "", false
	}
	return filepath.Join(dir, folderName), true
}

func getFileName(id conversation.TranscriptKey) string {
	if id.VaultID == "" {
		return getDigest(id.ChatID) + ".json"
	}
	return getPrefix(id) + strconv.FormatUint(id.Generation, 10) + ".json"
}

func getDigest(id string) string {
	digest := sha256.Sum256([]byte(id))
	return hex.EncodeToString(digest[:])
}
