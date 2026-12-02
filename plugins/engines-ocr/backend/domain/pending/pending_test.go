package pending_test

import (
	"maps"
	"testing"

	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/domain/pending"
)

func TestParseReadsWhatEncodeWrote(t *testing.T) {
	files := map[int64]string{7: "books/ohm.pdf", 9: "lectures/ohm.mp3"}
	content, err := pending.Encode(files)
	if err != nil {
		t.Fatal(err)
	}

	got, ok := pending.Parse(content)

	if !ok || !maps.Equal(got, files) {
		t.Errorf("Parse = %v, %v, want %v", got, ok, files)
	}
}

func TestParseRefusesContentOfAnotherVersion(t *testing.T) {
	for _, content := range []string{`{"version":2,"files":{}}`, `not json`} {
		if _, ok := pending.Parse([]byte(content)); ok {
			t.Errorf("Parse(%s) was accepted", content)
		}
	}
}

func TestParseInitializesEmptyMapWhenFilesIsNull(t *testing.T) {
	got, ok := pending.Parse([]byte(`{"version":1,"files":null}`))
	if !ok {
		t.Fatal("Parse returned ok=false, want true")
	}
	if got == nil || len(got) != 0 {
		t.Fatalf("Parse = %#v, want non-nil empty map", got)
	}
}
