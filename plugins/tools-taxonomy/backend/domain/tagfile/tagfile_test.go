package tagfile_test

import (
	"maps"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/plugins/tools-taxonomy/backend/domain/tagfile"
)

func TestParseAndEncode(t *testing.T) {
	want := map[int64]tagfile.Note{
		1: {Path: "a.md", Tags: []string{"Port", "Sea"}},
	}
	encoded, err := tagfile.Encode(want)
	if err != nil {
		t.Fatal(err)
	}
	got := tagfile.Parse(encoded)
	if !maps.EqualFunc(got, want, func(a, b tagfile.Note) bool {
		return a.Path == b.Path && slices.Equal(a.Tags, b.Tags)
	}) {
		t.Fatalf("Parse(Encode) = %+v, want %+v", got, want)
	}
	if got := tagfile.Parse([]byte(`{"version":1,"notes":{"1":{"path":"a.md","tags":["x"]}}}`)); got != nil {
		t.Fatalf("Parse(wrong version) = %+v, want nil", got)
	}
	if got := tagfile.Parse([]byte(`{"version":2,"notes":{"1":{"path":"a.md","tags":["x"]}},"bad":`)); got != nil {
		t.Fatalf("Parse(truncated json) = %+v, want nil", got)
	}
}
