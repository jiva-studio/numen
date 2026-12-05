package feed

import (
	"bytes"
	"encoding/json"
	"fmt"

	"github.com/jiva-studio/numen/plugins/tools-updater/backend/domain/release"
)

type fileRecord struct {
	Name     string `json:"name"`
	Platform string `json:"platform"`
	Arch     string `json:"arch"`
	Kind     string `json:"kind"`
	URL      string `json:"url"`
	Size     int64  `json:"size"`
	SHA256   string `json:"sha256"`
}

type manifestRecord struct {
	Version  string       `json:"version"`
	Build    buildRecord  `json:"build"`
	Commit   string       `json:"commit"`
	Stamp    string       `json:"stamp"`
	Channel  string       `json:"channel"`
	Notes    string       `json:"notes"`
	Released string       `json:"released"`
	Files    []fileRecord `json:"files"`
}

// buildRecord is the build number as the manifest writes it: a number or a text.
type buildRecord release.Build

// UnmarshalJSON reads a number or a text. A value that is neither names no build and is 0.
func (b *buildRecord) UnmarshalJSON(data []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return fmt.Errorf("read build number: %w", err)
	}
	switch decoded := value.(type) {
	case json.Number:
		*b = buildRecord(release.ParseBuild(decoded.String()))
	case string:
		*b = buildRecord(release.ParseBuild(decoded))
	default:
		*b = 0
	}
	return nil
}

// readManifest decodes the release manifest from JSON.
func readManifest(data []byte) (release.Manifest, error) {
	var record manifestRecord
	if err := json.Unmarshal(data, &record); err != nil {
		return release.Manifest{}, fmt.Errorf("read release manifest: %w", err)
	}
	files := make([]release.File, len(record.Files))
	for i, one := range record.Files {
		files[i] = release.File(one)
	}
	return release.Manifest{
		Version: record.Version, Build: release.Build(record.Build), Commit: record.Commit, Stamp: record.Stamp,
		Channel: record.Channel, Notes: record.Notes, Released: record.Released, Files: files,
	}, nil
}
