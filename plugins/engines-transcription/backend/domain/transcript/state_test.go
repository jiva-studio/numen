package transcript_test

import (
	"testing"

	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/domain/transcript"
)

func TestStateSurvivesEncoding(t *testing.T) {
	want := transcript.State{MS: 61000, Size: 2048, Failure: "the model crashed"}
	raw, err := want.Encode()
	if err != nil {
		t.Fatal(err)
	}
	got, err := transcript.ParseState(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestParseStateRefusesInvalidJSON(t *testing.T) {
	if _, err := transcript.ParseState([]byte("{broken")); err == nil {
		t.Fatal("ParseState accepted invalid JSON")
	}
}

func TestStateHasProgressOnceABatchIsKept(t *testing.T) {
	cases := []struct {
		state transcript.State
		want  bool
	}{
		{transcript.State{}, false},
		{transcript.State{Failure: "the model crashed"}, false},
		{transcript.State{MS: 1000}, true},
		{transcript.State{Size: 10}, true},
	}
	for _, c := range cases {
		if got := c.state.HasProgress(); got != c.want {
			t.Errorf("%+v.HasProgress() = %v, want %v", c.state, got, c.want)
		}
	}
}
