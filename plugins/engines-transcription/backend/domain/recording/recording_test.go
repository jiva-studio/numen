package recording

import (
	"slices"
	"testing"
)

func TestIsRecordingReadsTheExtensionInAnyCase(t *testing.T) {
	for file, want := range map[string]bool{
		"assets/lecture.wav":                    true,
		"assets/Lecture.MP3":                    true,
		"assets/lecture.mpga":                   true,
		"assets/lecture.flac":                   true,
		"Recording 2026-12-12 10-00-00.000.m4a": true,
		"assets/lecture.f4a":                    true,
		"notes/plan.md":                         false,
		"assets/lecture":                        false,
		"wav":                                   false,
		"assets/cover.png":                      false,
		"archive.wav.zip":                       false,
		"folder.mp3/readme":                     false,
	} {
		if got := IsRecording(file); got != want {
			t.Errorf("IsRecording(%q) = %v, want %v", file, got, want)
		}
	}
}

// A recording in a format the decoder does not read is not taken, so it is neither transcribed
// automatically nor accepted by the Transcribe command.
func TestIsRecordingRefusesFormatsTheDecoderDoesNotRead(t *testing.T) {
	for _, file := range []string{
		"assets/memo.m4b", "assets/memo.aac", "assets/memo.ogg", "assets/memo.opus", "assets/memo.webm",
		"assets/memo.aiff", "clips/tides.mkv", "clips/tides.mp4", "clips/tides.mov",
	} {
		if IsRecording(file) {
			t.Errorf("IsRecording(%q) = true, want false", file)
		}
	}
}

func TestJoinFormatNamesNamesEveryFormatInOnePhrase(t *testing.T) {
	if got, want := JoinFormatNames(), "WAV, MP3, FLAC or M4A"; got != want {
		t.Errorf("JoinFormatNames() = %q, want %q", got, want)
	}
}

func TestListContentTypesReturnsTheTypeOfEachFormat(t *testing.T) {
	want := []string{"audio/vnd.wave", "audio/mpeg", "audio/flac", "audio/mp4"}
	if got := ListContentTypes(); !slices.Equal(got, want) {
		t.Errorf("ListContentTypes() = %v, want %v", got, want)
	}
}
