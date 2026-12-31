package transcript_test

import (
	"testing"

	"github.com/jiva-studio/numen/plugins/engines-speech/backend/domain/transcript"
)

func TestStateIsEmptyRecognizesOnlyTheZeroState(t *testing.T) {
	for _, test := range []struct {
		name  string
		state transcript.State
		want  bool
	}{
		{"zero state", transcript.State{}, true},
		{"position", transcript.State{MS: 1}, false},
		{"segment count", transcript.State{SegmentCount: 1}, false},
		{"failure", transcript.State{Failure: "network"}, false},
		{"every field", transcript.State{MS: 1, SegmentCount: 2, Failure: "network"}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := test.state.IsEmpty(); got != test.want {
				t.Errorf("IsEmpty() = %t, want %t for %+v", got, test.want, test.state)
			}
		})
	}
}
