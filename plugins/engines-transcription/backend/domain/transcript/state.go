package transcript

// State is what is kept of a transcription that has not ended: how far its partial transcript got,
// as the millisecond of the recording and the size of the partial file at that moment, and the
// reason its last run failed. The zero State keeps nothing.
type State struct {
	MS           int
	SegmentCount int
	Failure      string
}

// HasProgress reports whether the state records a partial transcript.
func (s State) HasProgress() bool {
	return s.MS > 0 || s.SegmentCount > 0
}
