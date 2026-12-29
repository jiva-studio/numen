package transcript_test

import (
	"testing"

	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/domain/transcript"
)

func TestStateHasProgress(t *testing.T) {
	cases := []struct {
		state transcript.State
		want  bool
	}{
		{transcript.State{}, false},
		{transcript.State{Failure: "the model crashed"}, false},
		{transcript.State{MS: 1000}, true},
		{transcript.State{SegmentCount: 10}, true},
	}
	for _, c := range cases {
		if got := c.state.HasProgress(); got != c.want {
			t.Errorf("%+v.HasProgress() = %v, want %v", c.state, got, c.want)
		}
	}
}
