package ytdlp

import (
	"slices"
	"strings"
	"testing"
)

func TestParseInfo(t *testing.T) {
	raw := []byte(`{
		"title": "  Tidal Mill  ",
		"language": "en",
		"duration": 12.5,
		"filesize": 1000,
		"filesize_approx": 2500,
		"subtitles": {"fr": [{}], "en": [{}]},
		"automatic_captions": {"es": [{}], "de": [{}]}
	}`)
	info, err := ParseInfo(raw)
	if err != nil {
		t.Fatalf("ParseInfo: %v", err)
	}
	if info.Title != "Tidal Mill" {
		t.Errorf("Title = %q, want %q", info.Title, "Tidal Mill")
	}
	if info.Language != "en" {
		t.Errorf("Language = %q, want %q", info.Language, "en")
	}
	if info.Length != 12500 {
		t.Errorf("Length = %d, want 12500", info.Length)
	}
	if info.Bytes != 2500 {
		t.Errorf("Bytes = %d, want 2500", info.Bytes)
	}
	if !slices.Equal(info.Captions, []string{"en", "fr"}) {
		t.Errorf("Captions = %v, want [en fr]", info.Captions)
	}
	if !slices.Equal(info.IsAutomatic, []string{"de", "es"}) {
		t.Errorf("IsAutomatic = %v, want [de es]", info.IsAutomatic)
	}
}

func TestParseInfoErrorsAndSparseInput(t *testing.T) {
	info, err := ParseInfo([]byte(`{}`))
	if err != nil {
		t.Fatalf("ParseInfo({}): %v", err)
	}
	if info.Title != "" || info.Length != 0 || info.Bytes != 0 || len(info.Captions) != 0 || len(info.IsAutomatic) != 0 {
		t.Errorf("ParseInfo({}) = %+v, want empty Info", info)
	}

	if _, err := ParseInfo([]byte(`not json`)); err == nil {
		t.Fatal("ParseInfo(invalid JSON) returned nil error")
	}

	_, err = ParseInfo([]byte(`{"duration": "not-a-number"}`))
	if err == nil || !strings.Contains(err.Error(), "read duration") {
		t.Errorf("ParseInfo(bad field) = %v, want error naming duration", err)
	}
}

func TestParseCues(t *testing.T) {
	raw := []byte(`{
		"events": [
			{"tStartMs": 2000, "dDurationMs": 1500, "segs": [{"utf8": " second "}, {"utf8": "line\n"}]},
			{"tStartMs": 1000, "dDurationMs": 2000, "segs": [{"utf8": "first"}, {"utf8": "  cue"}]},
			{"tStartMs": 1500, "dDurationMs": 500, "aAppend": 1, "segs": [{"utf8": "ignored"}]},
			{"tStartMs": 3000, "dDurationMs": 500, "segs": [{"utf8": "   \n\t "}]},
			{"tStartMs": 4000, "dDurationMs": -500, "segs": [{"utf8": "clamped"}]}
		]
	}`)
	cues, err := ParseCues(raw)
	if err != nil {
		t.Fatalf("ParseCues: %v", err)
	}
	want := []Cue{
		{Text: "first cue", From: 1000, To: 2000},
		{Text: "second line", From: 2000, To: 3500},
		{Text: "clamped", From: 4000, To: 4000},
	}
	if !slices.Equal(cues, want) {
		t.Errorf("ParseCues = %+v, want %+v", cues, want)
	}
}

func TestParseCuesRejectsInvalidJSON(t *testing.T) {
	if _, err := ParseCues([]byte(`{bad`)); err == nil {
		t.Fatal("ParseCues(invalid JSON) returned nil error")
	}
}
