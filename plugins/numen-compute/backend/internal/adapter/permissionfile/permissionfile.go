// Package permissionfile keeps the permission of the person in the data folder the host grants the plugin, which stays
// on this device.
package permissionfile

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/permission"
)

const (
	fileName = "ai-permission.json"
	fileMode = 0o600
)

// document is the stored form.
type document struct {
	State permission.State `json:"state"`
}

// File is the file of the permission in the folder getDir returns.
type File struct {
	getDir func() (string, error)
}

// New opens nothing: getDir is called at each Read and Write.
func New(getDir func() (string, error)) File {
	return File{getDir: getDir}
}

// Read returns the decision kept, and permission.Undecided where none is kept or it cannot be read.
func (f File) Read() permission.State {
	path, err := f.getPath()
	if err != nil {
		return permission.Undecided
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return permission.Undecided
	}
	var stored document
	if json.Unmarshal(data, &stored) != nil {
		return permission.Undecided
	}
	if stored.State != permission.Allowed && stored.State != permission.Off {
		return permission.Undecided
	}
	return stored.State
}

// Write keeps the decision, whole: it writes a file beside and renames it over the kept one.
func (f File) Write(state permission.State) error {
	path, err := f.getPath()
	if err != nil {
		return fmt.Errorf("write the permission: %w", err)
	}
	data, err := json.Marshal(document{State: state})
	if err != nil {
		return fmt.Errorf("write the permission: %w", err)
	}
	temporary := path + ".tmp"
	if err := os.WriteFile(temporary, data, fileMode); err != nil {
		return fmt.Errorf("write the permission: %w", err)
	}
	if err := os.Rename(temporary, path); err != nil {
		return errors.Join(fmt.Errorf("write the permission: %w", err), os.Remove(temporary))
	}
	return nil
}

func (f File) getPath() (string, error) {
	dir, err := f.getDir()
	if err != nil {
		return "", err
	}
	if dir == "" {
		return "", os.ErrNotExist
	}
	return filepath.Join(dir, fileName), nil
}
