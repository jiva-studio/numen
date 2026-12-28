package transcriptjson

import (
	"encoding/json"

	"github.com/jiva-studio/numen/plugins/engines-speech/backend/domain/transcript"
)

type requests struct {
	Requests []request `json:"requests"`
}

type request struct {
	Path     string `json:"path"`
	Language string `json:"language"`
}

// ParseRequests returns the requests the content keeps, by the path of the recording.
func (Codec) ParseRequests(raw []byte) (map[string]transcript.Request, error) {
	var stored requests
	if err := json.Unmarshal(raw, &stored); err != nil {
		return nil, err
	}
	kept := make(map[string]transcript.Request, len(stored.Requests))
	for _, one := range stored.Requests {
		kept[one.Path] = transcript.Request{Language: one.Language}
	}
	return kept, nil
}

// EncodeRequests returns the bytes ParseRequests reads.
func (Codec) EncodeRequests(kept map[string]transcript.Request) ([]byte, error) {
	stored := requests{Requests: make([]request, 0, len(kept))}
	for path, one := range kept {
		stored.Requests = append(stored.Requests, request{Path: path, Language: one.Language})
	}
	return json.Marshal(stored)
}
