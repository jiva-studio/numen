package ytdlp

import (
	"slices"
	"testing"
)

func TestTrimOverlapsKeepsTheOrderOfCuesWithTheSameStart(t *testing.T) {
	cues := []Cue{
		{Text: "last", From: 90, To: 120},
		{Text: "first", From: 30, To: 80},
		{Text: "second", From: 30, To: 100},
	}
	want := []Cue{
		{Text: "first", From: 30, To: 30},
		{Text: "second", From: 30, To: 90},
		{Text: "last", From: 90, To: 120},
	}
	if got := TrimOverlaps(cues); !slices.Equal(got, want) {
		t.Errorf("TrimOverlaps = %v, want %v", got, want)
	}
}
