package scan

import (
	"reflect"
	"testing"

	"github.com/jiva-studio/numen/plugins/todos/backend/filter"
)

func TestParseTagsReadsAListAndASingleValue(t *testing.T) {
	for name, c := range map[string]struct {
		value any
		want  []string
	}{
		"a list":                        {[]any{"port", "sea"}, []string{"port", "sea"}},
		"a single value":                {"port", []string{"port"}},
		"a hash is dropped":             {[]any{"#port"}, []string{"port"}},
		"spaces are trimmed":            {[]any{"  port  "}, []string{"port"}},
		"case repeats are dropped":      {[]any{"Port", "port"}, []string{"Port"}},
		"a nested tag is one tag":       {[]any{"projects/web"}, []string{"projects/web"}},
		"segments are trimmed":          {"projects / web", []string{"projects/web"}},
		"a number is a tag":             {[]any{float64(2026)}, []string{"2026"}},
		"empty and other items are out": {[]any{"", "#", true, nil}, nil},
		"nothing":                       {nil, nil},
	} {
		if got := parseTags(c.value); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: parseTags(%v) = %q, want %q", name, c.value, got, c.want)
		}
	}
}

func newTaggedFixture(tags map[string]any) *fixture {
	f := newFixture(nil)
	for path, value := range tags {
		f.vault.SetNote(path, "- [ ] one")
		f.vault.SetTags(path, value)
	}
	return f
}

func TestListFieldsCountsTheTagsOfNotesCaseInsensitivelyAndReplacesThemWhenTheFrontmatterChanges(t *testing.T) {
	f := newTaggedFixture(map[string]any{"a.md": []any{"Port", "sea"}, "b.md": "port", "c.md": nil})
	if err := f.index.Scan(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got, want := formatCounts(f.index.ListFields().Tags), []string{"Port=2", "sea=1"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("tags = %v, want %v", got, want)
	}

	f.vault.SetTags("a.md", []any{"wharf"})
	if err := f.index.Refresh(t.Context(), []string{"a.md"}, nil); err != nil {
		t.Fatal(err)
	}

	if got, want := formatCounts(f.index.ListFields().Tags), []string{"Port=1", "wharf=1"}; !reflect.DeepEqual(got, want) {
		t.Errorf("tags = %v, want %v", got, want)
	}
}

func TestTagsOfANoteAreNotTagsOfItsTasks(t *testing.T) {
	f := newTaggedFixture(map[string]any{"a.md": []any{"port"}})
	if err := f.index.Scan(t.Context()); err != nil {
		t.Fatal(err)
	}

	got := f.index.List(today, filter.Filter{}, 10).Tasks

	if len(got) != 1 || len(got[0].Contexts) != 0 || len(got[0].Projects) != 0 {
		t.Errorf("tasks = %+v, want one without projects and contexts", got)
	}
}

func TestListFieldsCountsATagTypedInTwoUnicodeFormsAsOneTag(t *testing.T) {
	f := newTaggedFixture(map[string]any{"a.md": []any{"café"}, "b.md": []any{"café"}})
	if err := f.index.Scan(t.Context()); err != nil {
		t.Fatal(err)
	}

	if got := f.index.ListFields().Tags; len(got) != 1 || got[0].Count != 2 {
		t.Errorf("tags = %v, want one tag counted twice: the composed and decomposed forms are one tag", formatCounts(got))
	}
}

func TestListFieldsCountsANoteWithATagInTwoUnicodeFormsOnce(t *testing.T) {
	f := newTaggedFixture(map[string]any{"a.md": []any{"café", "café"}, "b.md": []any{"café"}})
	if err := f.index.Scan(t.Context()); err != nil {
		t.Fatal(err)
	}

	if got, want := formatCounts(f.index.ListFields().Tags), []string{"café=2"}; !reflect.DeepEqual(got, want) {
		t.Errorf("tags = %v, want %v: a note that holds the composed and decomposed forms of one tag counts once", got, want)
	}
}
