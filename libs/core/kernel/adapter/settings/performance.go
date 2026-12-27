package settings

import (
	"errors"
	"io/fs"
	"os"
)

// Performance is the settings section for workload and resource profile.
type Performance struct {
	Profile               string `json:"profile"`
	DisableDmabufRenderer bool   `json:"disableDmabufRenderer"`
}

// Compute is the settings section for the hardware that local computation uses.
type Compute struct {
	Device string `json:"device"`
}

// ReadDisableDmabufRenderer reads performance.disableDmabufRenderer from the settings file at path without
// writing anything. A file that is not there or cannot be read leaves the default.
func ReadDisableDmabufRenderer(path string) bool {
	store := &Store{files: NewFiles()}
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		return store.createDefaultFile().Performance.DisableDmabufRenderer
	}
	file, err := store.ReadUncheckedAt(path)
	if err != nil {
		return store.createDefaultFile().Performance.DisableDmabufRenderer
	}
	return file.Performance.DisableDmabufRenderer
}
