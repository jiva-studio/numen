// Package pendingjson is the JSON of the file of the plugin's store folder that keeps the files whose
// transcription has not ended, by the number the index keeps each file under.
package pendingjson

import "encoding/json"

const version = 1

type file struct {
	Version int              `json:"version"`
	Files   map[int64]string `json:"files"`
}

// Codec reads and writes the file of the pending recordings.
type Codec struct{}

// ParseFiles returns the files the content keeps, and false for content that is not of this version.
func (Codec) ParseFiles(content []byte) (map[int64]string, bool) {
	var stored file
	if json.Unmarshal(content, &stored) != nil || stored.Version != version {
		return nil, false
	}
	if stored.Files == nil {
		stored.Files = map[int64]string{}
	}
	return stored.Files, true
}

// EncodeFiles returns the content that keeps the files.
func (Codec) EncodeFiles(files map[int64]string) ([]byte, error) {
	return json.Marshal(file{Version: version, Files: files})
}
