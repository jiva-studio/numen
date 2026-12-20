package recording_test

import (
	"testing"

	"github.com/jiva-studio/numen/plugins/connections-compute/backend/domain/recording"
)

func TestARecordingIsKnownByItsExtensionInAnyCase(t *testing.T) {
	cases := map[string]string{
		"Lectures/tide.mp3":  "audio/mpeg",
		"Lectures/Tide.M4A":  "audio/mp4",
		"voice/morning.ogg":  "audio/ogg",
		"voice/morning.opus": "audio/ogg",
		"field/harbor.wav":   "audio/vnd.wave",
		"field/harbor.flac":  "audio/flac",
		"memo/call.aac":      "audio/aac",
		"memo/old-phone.amr": "audio/AMR",
	}
	for file, want := range cases {
		got, isRecording := recording.GetContentType(file)
		if !isRecording || got != want {
			t.Errorf("GetContentType(%q) = %q, %v, want %q", file, got, isRecording, want)
		}
	}
}

func TestANoteAVideoAndAFileWithoutExtensionAreNoRecordings(t *testing.T) {
	for _, file := range []string{"Lectures/tide.md", "clips/harbor.mp4", "Lectures/tide", "Lectures/mp3"} {
		if recording.IsRecording(file) {
			t.Errorf("%q counts as a recording", file)
		}
	}
}

func TestTheFormatsAreNamedByTheirFirstExtensionsWithOrBeforeTheLast(t *testing.T) {
	if got, want := recording.JoinFormatNames(), "wav, mp3, flac, f4a, oga, aac or amr"; got != want {
		t.Errorf("JoinFormatNames() = %q, want %q", got, want)
	}
}
