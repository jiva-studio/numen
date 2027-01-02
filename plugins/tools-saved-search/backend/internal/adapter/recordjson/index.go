package recordjson

import (
	"encoding/json"

	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/domain/indexstate"
)

type indexedFile struct {
	Path string `json:"path"`
	Hash string `json:"hash"`
}

type index struct {
	FeedID    string                `json:"feedId"`
	Seq       int64                 `json:"seq"`
	Recipe    string                `json:"recipe"`
	Reranking string                `json:"reranking,omitempty"`
	Files     map[int64]indexedFile `json:"files"`
}

// IndexCodec is the JSON form of the indexed sources of a vault.
type IndexCodec struct{}

// Encode uses the source numbers as keys and keeps the model recipe once per vault.
func (IndexCodec) Encode(state indexstate.State) ([]byte, error) {
	files := make(map[int64]indexedFile, len(state.Files))
	for id, file := range state.Files {
		files[id] = indexedFile(file)
	}
	return json.Marshal(index{FeedID: state.FeedID, Seq: state.Seq, Recipe: state.Recipe, Reranking: state.Reranking, Files: files})
}

// Decode returns false for missing or invalid state.
func (IndexCodec) Decode(raw []byte) (indexstate.State, bool) {
	var data index
	if json.Unmarshal(raw, &data) != nil || data.Files == nil || data.FeedID == "" || data.Seq < 0 {
		return indexstate.State{}, false
	}
	files := make(map[int64]indexstate.File, len(data.Files))
	for id, file := range data.Files {
		files[id] = indexstate.File(file)
	}
	return indexstate.State{FeedID: data.FeedID, Seq: data.Seq, Recipe: data.Recipe, Reranking: data.Reranking, Files: files}, true
}
