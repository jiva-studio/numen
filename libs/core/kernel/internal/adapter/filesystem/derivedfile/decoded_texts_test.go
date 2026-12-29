package derivedfile_test

import (
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/text"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/derivedfile"
)

func readText(t *testing.T, stores derivedfile.TextStores, v domain.Vault, name string) text.File {
	t.Helper()
	file, err := openTextFiles(t, stores, v).ReadTextFile(t.Context(), name)
	if err != nil {
		t.Fatal(err)
	}
	return file
}

// A file read through the decoded texts is the file read without them, on the first read and on the next.
func TestDecodedTextsReturnTheContentOfTheFile(t *testing.T) {
	v := domain.Vault{ID: "v", Path: t.TempDir()}
	plain := derivedfile.TextStores{}
	kept := derivedfile.TextStores{Decoded: derivedfile.NewDecodedTexts(derivedfile.DefaultDecodedBudget)}
	name, err := openTextFiles(t, plain, v).WriteTextFile(t.Context(), newLecture(), []domain.TextSegment{
		{Text: "The river runs to the sea.\n", Heading: "Rivers", Selector: `{"t":[0,2.5]}`},
		{Text: "The wind blows over it.", Selector: `{"t":[2.5,4]}`},
	})
	if err != nil {
		t.Fatal(err)
	}

	want := readText(t, plain, v, name)
	for _, read := range []string{"first", "second"} {
		got := readText(t, kept, v, name)
		if got.TextHash != want.TextHash || !slices.Equal(got.Segments, want.Segments) {
			t.Fatalf("the %s read is %+v, want %+v", read, got, want)
		}
	}
}
