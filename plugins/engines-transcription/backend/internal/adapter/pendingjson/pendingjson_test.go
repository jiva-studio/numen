package pendingjson_test

import (
	"maps"
	"testing"

	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/internal/adapter/pendingjson"
)

func TestParseFilesReadsWhatEncodeFilesWrote(t *testing.T) {
	files := map[int64]string{7: "books/ohm.mp3", 9: "lectures/ohm.mp4"}
	content, err := pendingjson.Codec{}.EncodeFiles(files)
	if err != nil {
		t.Fatal(err)
	}

	got, ok := pendingjson.Codec{}.ParseFiles(content)

	if !ok || !maps.Equal(got, files) {
		t.Errorf("ParseFiles = %v, %v, want %v", got, ok, files)
	}
}

func TestParseFilesRefusesContentOfAnotherVersion(t *testing.T) {
	for _, content := range []string{`{"version":2,"files":{}}`, `not json`} {
		if _, ok := (pendingjson.Codec{}).ParseFiles([]byte(content)); ok {
			t.Errorf("ParseFiles(%s) was accepted", content)
		}
	}
}

func TestParseFilesInitializesEmptyMapWhenFilesIsNull(t *testing.T) {
	got, ok := pendingjson.Codec{}.ParseFiles([]byte(`{"version":1,"files":null}`))
	if !ok {
		t.Fatal("ParseFiles returned ok=false, want true")
	}
	if got == nil || len(got) != 0 {
		t.Fatalf("ParseFiles = %#v, want non-nil empty map", got)
	}
}
