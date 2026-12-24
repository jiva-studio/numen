package transcriptfile

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/jiva-studio/numen/plugins/agents-numen/backend/conversation"
)

func getPrefix(key conversation.TranscriptKey) string {
	prefix := getDigest(key.VaultID) + "-"
	if key.ChatID != "" {
		prefix += getDigest(key.ChatID) + "-"
	}
	return prefix
}

func (f Folder) getMarkers() string {
	dir, err := f.getDir()
	if err != nil || dir == "" {
		return ""
	}
	return filepath.Join(dir, "forgotten")
}

// GetGeneration checks the deletion marker before returning the current vault generation.
func (f Folder) GetGeneration(key conversation.TranscriptKey) (uint64, error) {
	if key.VaultID == "" {
		return 0, nil
	}
	markers := f.getMarkers()
	if markers == "" {
		return f.memory.getGeneration(key)
	}
	if key.ChatID != "" {
		_, err := os.Stat(filepath.Join(markers, getPrefix(key)+"deleted"))
		if err == nil {
			return 0, conversation.ErrForgotten
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return 0, err
		}
	}
	return readGeneration(filepath.Join(markers, getDigest(key.VaultID)))
}

func readGeneration(path string) (uint64, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return strconv.ParseUint(string(raw), 10, 64)
}

func (f Folder) checkGeneration(key conversation.TranscriptKey) error {
	generation, err := f.GetGeneration(key)
	if err != nil {
		return err
	}
	if generation != key.Generation {
		return conversation.ErrForgotten
	}
	return nil
}

// Forget records the invalidation outside the pruned transcript folder before removing the files.
func (f Folder) Forget(key conversation.TranscriptKey) error {
	if key.VaultID == "" {
		return errors.New("a vault is required to forget transcripts")
	}
	return f.withVaultLock(key.VaultID, func(markers string) error {
		if markers == "" {
			return f.memory.forget(key)
		}
		if err := writeMarker(markers, key); err != nil {
			return err
		}
		return f.removeTranscripts(getPrefix(key))
	})
}

func (f Folder) withVaultLock(vaultID string, run func(string) error) (err error) {
	markers := f.getMarkers()
	if markers == "" {
		return run(markers)
	}
	if err := os.MkdirAll(markers, dirMode); err != nil {
		return err
	}
	// The lock survives transcript pruning and covers generation changes and cleanup.
	release, err := lockVault(filepath.Join(markers, getDigest(vaultID)+".lock"))
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, release()) }()
	return run(markers)
}

func writeMarker(markers string, key conversation.TranscriptKey) error {
	if key.ChatID != "" {
		return os.WriteFile(filepath.Join(markers, getPrefix(key)+"deleted"), nil, fileMode)
	}
	path := filepath.Join(markers, getDigest(key.VaultID))
	generation, err := readGeneration(path)
	if err != nil {
		return err
	}
	next, err := incrementGeneration(generation)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(markers, "generation-")
	if err != nil {
		return err
	}
	_, err = tmp.WriteString(strconv.FormatUint(next, 10))
	if err := errors.Join(err, tmp.Close()); err != nil {
		return errors.Join(err, removeFile(tmp.Name()))
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return errors.Join(err, removeFile(tmp.Name()))
	}
	return nil
}

func incrementGeneration(generation uint64) (uint64, error) {
	if generation == ^uint64(0) {
		return 0, errors.New("the transcript generation is exhausted")
	}
	return generation + 1, nil
}

func (f Folder) removeTranscripts(prefix string) error {
	folder, isGranted := f.getPath()
	if !isGranted {
		return errors.New("the transcript folder is unavailable")
	}
	files, err := os.ReadDir(folder)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var failures []error
	for _, file := range files {
		if strings.HasPrefix(file.Name(), prefix) {
			failures = append(failures, removeFile(filepath.Join(folder, file.Name())))
		}
	}
	if err := errors.Join(failures...); err != nil {
		return fmt.Errorf("remove the transcripts: %w", err)
	}
	return nil
}
