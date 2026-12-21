// Package offerfile keeps, in the data folder the host grants the plugin, whether this device could offer the agent
// the transcription of Numen Compute at its last answer.
package offerfile

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const (
	fileName = "agent-offer.json"
	fileMode = 0o600
)

// document is the stored form.
type document struct {
	IsAvailable bool `json:"isAvailable"`
}

// File is the file of the answer in the folder getDir returns at each call; where it returns none, nothing is kept.
type File struct {
	getDir func() (string, error)
}

// New opens nothing: getDir is called at each Read and Write.
func New(getDir func() (string, error)) File {
	return File{getDir: getDir}
}

// Read returns the answer kept, and false where none is kept or it cannot be read.
func (f File) Read() (isAvailable bool, isKept bool) {
	path, ok := f.getPath()
	if !ok {
		return false, false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return false, false
	}
	var stored document
	if json.Unmarshal(data, &stored) != nil {
		return false, false
	}
	return stored.IsAvailable, true
}

// Write keeps the answer, whole: it writes a file beside and renames it over the kept one.
func (f File) Write(isAvailable bool) error {
	path, ok := f.getPath()
	if !ok {
		return nil
	}
	data, err := json.Marshal(document{IsAvailable: isAvailable})
	if err != nil {
		return fmt.Errorf("write the offer of transcription: %w", err)
	}
	temporary := path + ".tmp"
	if err := os.WriteFile(temporary, data, fileMode); err != nil {
		return fmt.Errorf("write the offer of transcription: %w", err)
	}
	if err := os.Rename(temporary, path); err != nil {
		return errors.Join(fmt.Errorf("write the offer of transcription: %w", err), os.Remove(temporary))
	}
	return nil
}

func (f File) getPath() (string, bool) {
	dir, err := f.getDir()
	if err != nil || dir == "" {
		return "", false
	}
	return filepath.Join(dir, fileName), true
}
