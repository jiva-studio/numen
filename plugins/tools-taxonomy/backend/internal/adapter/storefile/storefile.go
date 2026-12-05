// Package storefile reads and writes the content of the files the plugin keeps in its folder of the
// store: tags.json and recent.json.
package storefile

import (
	"encoding/json"

	"github.com/jiva-studio/numen/plugins/tools-taxonomy/backend/domain/tagfile"
)

const version = 2

type noteRecord struct {
	Path string   `json:"path"`
	Tags []string `json:"tags"`
}

type tagsRecord struct {
	Version int                  `json:"version"`
	Notes   map[int64]noteRecord `json:"notes"`
}

// Tags is the JSON content of tags.json.
type Tags struct{}

// Decode returns the notes the content keeps, and nil for content that is not of this version.
func (Tags) Decode(content []byte) map[int64]tagfile.Note {
	var stored tagsRecord
	if json.Unmarshal(content, &stored) != nil || stored.Version != version {
		return nil
	}
	if stored.Notes == nil {
		return nil
	}
	notes := make(map[int64]tagfile.Note, len(stored.Notes))
	for id, one := range stored.Notes {
		notes[id] = tagfile.Note{Path: one.Path, Tags: one.Tags}
	}
	return notes
}

// Encode returns the content that keeps the notes.
func (Tags) Encode(notes map[int64]tagfile.Note) ([]byte, error) {
	stored := tagsRecord{Version: version, Notes: nil}
	if notes != nil {
		stored.Notes = make(map[int64]noteRecord, len(notes))
	}
	for id, one := range notes {
		stored.Notes[id] = noteRecord{Path: one.Path, Tags: one.Tags}
	}
	return json.Marshal(stored)
}

// Recent is the JSON content of recent.json: the tags most recently set, the latest first.
type Recent struct{}

// Decode returns the tags the content keeps, and nil for content that is not a list of tags.
func (Recent) Decode(content []byte) []string {
	var list []string
	if json.Unmarshal(content, &list) != nil {
		return nil
	}
	return list
}

// Encode returns the content that keeps the tags.
func (Recent) Encode(list []string) ([]byte, error) {
	return json.Marshal(list)
}
