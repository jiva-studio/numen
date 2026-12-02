package transcript

import "encoding/json"

// State is what is kept of a transcription that has not ended: how far its partial transcript got,
// as the millisecond of the recording and the size of the partial file at that moment, and the
// reason its last run failed. The zero State keeps nothing.
type State struct {
	MS      int    `json:"ms,omitempty"`
	Size    int64  `json:"size,omitempty"`
	Failure string `json:"failure,omitempty"`
}

// ParseState reads the bytes Encode wrote.
func ParseState(raw []byte) (State, error) {
	var state State
	if err := json.Unmarshal(raw, &state); err != nil {
		return State{}, err
	}
	return state, nil
}

// Encode returns the bytes ParseState reads.
func (s State) Encode() ([]byte, error) {
	return json.Marshal(s)
}

// HasProgress reports whether the state records a partial transcript.
func (s State) HasProgress() bool {
	return s.MS > 0 || s.Size > 0
}
