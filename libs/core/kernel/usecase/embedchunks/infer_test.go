package embedchunks

import (
	"context"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/text"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// versionTexts is the text of each version of one path, by the key of the version.
type versionTexts map[string]string

func (versionTexts) FindLiveVersion(context.Context, string, string) (domain.TextVersionID, error) {
	return "", text.ErrNoText
}

func (versionTexts) GetLiveText(context.Context, string, string) (domain.VersionText, error) {
	return domain.VersionText{}, text.ErrNoText
}

func (v versionTexts) GetVersionText(_ context.Context, path string, id domain.TextVersionID) (domain.VersionText, error) {
	for key, prose := range v {
		version := domain.TextVersion{Path: path, PluginID: "test.books", Key: key}
		if version.GetID() == id {
			return domain.NewVersionText(version, []domain.TextSegment{{Text: prose}}), nil
		}
	}
	return domain.VersionText{}, text.ErrNoText
}

func TestReadTextReadsEachVersionOfAPath(t *testing.T) {
	t.Parallel()
	source := extractor{texts: versionTexts{"first": "The first edition.", "second": "The revised second edition."}}
	second := domain.NewTextVersionID("test.books", "second")
	if _, _, err := source.readChunkSource(t.Context(), domain.SearchResult{Path: "Gita.pdf", VersionID: string(domain.NewTextVersionID("test.books", "first"))}); err != nil {
		t.Fatal(err)
	}

	got, isIndexed, err := source.readChunkSource(t.Context(), domain.SearchResult{Path: "Gita.pdf", VersionID: string(second)})

	if err != nil || !isIndexed || got != "The revised second edition." {
		t.Fatalf("the text of version %s = %q, %v, %v, want the text of that version", second, got, isIndexed, err)
	}
}
