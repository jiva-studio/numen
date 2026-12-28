package transcript

// State is what is kept of a transcription that has not ended: how far its partial transcript got,
// as the millisecond of the recording and the size of the partial file at that moment, and the
// reason its last run failed. The zero State keeps nothing.
type State struct {
	MS      int
	Size    int64
	Failure string
}

// IsEmpty reports whether the state keeps nothing.
func (s State) IsEmpty() bool { return s.MS == 0 && s.Size == 0 && s.Failure == "" }
