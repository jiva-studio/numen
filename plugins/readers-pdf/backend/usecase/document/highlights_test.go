package document

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/readers-pdf/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/readers-pdf/backend/pdf"
)

func newLayer() domain.TextVersion {
	return domain.TextVersion{Path: "tiny.pdf", PluginID: testsupport.PluginID, Key: "layer"}
}

func setLayer(space *testsupport.Space) {
	recognition := domain.TextVersion{Path: "tiny.pdf", PluginID: "md.numen.ocr", Key: "recognition"}
	space.Texts.SetListing("tiny.pdf", host.TextVersionList{Versions: []domain.TextVersion{recognition, newLayer()}, Live: newLayer().GetID()})
	space.Texts.SetPages(
		"tiny.pdf",
		[]domain.TextSegment{{Text: "Alpha ", Selector: `{"page":1,"boxes":[[0.125,0.25,0.25,0.5]]}`}},
		[]domain.TextSegment{{Text: "beta ", Selector: `{"page":1,"boxes":[[0.5,0.25,0.75,0.5]]}`}},
		[]domain.TextSegment{{Text: "gamma", Selector: `{"page":2,"boxes":[[0.125,0.25,0.25,0.5]]}`}},
	)
}

func newHighlightReader(space *testsupport.Space) *Reader {
	return NewReader(
		func(domain.VaultID) host.FileReader { return space.Vault },
		func(domain.VaultID) LiveTexts { return space.Texts }, nil)
}

func TestGetHighlightsPlacesEachRangeOnItsPages(t *testing.T) {
	space := newSpaceWith("tiny.pdf", nil)
	setLayer(space)

	places, err := newHighlightReader(space).GetHighlights(t.Context(), "vault", "tiny.pdf", []domain.ByteRange{{Start: 11, End: 16}, {Start: 6, End: 16}})
	if err != nil {
		t.Fatal(err)
	}

	beta := Place{Page: 0, Rects: []pdf.Rect{{MinX: 0.5, MinY: 0.25, MaxX: 0.75, MaxY: 0.5}}}
	gamma := Place{Page: 1, Rects: []pdf.Rect{{MinX: 0.125, MinY: 0.25, MaxX: 0.25, MaxY: 0.5}}}
	if want := [][]Place{{gamma}, {beta, gamma}}; !reflect.DeepEqual(places, want) {
		t.Errorf("the places are %+v, want %+v", places, want)
	}
}

func TestGetHighlightsReadsTheTextUpToTheEndOfItsLastRange(t *testing.T) {
	for end, want := range map[int][]string{6: {""}, 7: {"", "1"}, 11: {"", "1"}, 12: {"", "1", "2"}, 40: {"", "1", "2"}} {
		space := newSpaceWith("tiny.pdf", nil)
		setLayer(space)

		if _, err := newHighlightReader(space).GetHighlights(t.Context(), "vault", "tiny.pdf", []domain.ByteRange{{Start: 0, End: end}, {Start: 0, End: 1}}); err != nil {
			t.Fatal(err)
		}

		if cursors := space.Texts.ListCursors(); !slices.Equal(cursors, want) {
			t.Errorf("the pages read for a range up to %d are %q, want %q", end, cursors, want)
		}
	}
}

func TestGetHighlightsPlacesNothingWithoutALiveVersion(t *testing.T) {
	for name, setTexts := range map[string]func(texts *testsupport.Texts){
		"no version":          func(*testsupport.Texts) {},
		"no text of the file": func(texts *testsupport.Texts) { texts.SetError("ListVersions", host.ErrNotExist) },
		"no live version": func(texts *testsupport.Texts) {
			texts.SetListing("tiny.pdf", host.TextVersionList{Versions: []domain.TextVersion{newLayer()}, Live: ""})
		},
		"a live version not listed": func(texts *testsupport.Texts) {
			texts.SetListing("tiny.pdf", host.TextVersionList{Versions: nil, Live: newLayer().GetID()})
		},
	} {
		space := newSpaceWith("tiny.pdf", nil)
		setTexts(space.Texts)

		places, err := newHighlightReader(space).GetHighlights(t.Context(), "vault", "tiny.pdf", []domain.ByteRange{{Start: 0, End: 5}})

		if err != nil || len(places) != 1 || len(places[0]) != 0 {
			t.Errorf("%s: the places are %+v (%v), want one range with none", name, places, err)
		}
	}
}

func TestGetHighlightsNamesTheFailureToReadTheText(t *testing.T) {
	for _, call := range []string{"ListVersions", "ReadText"} {
		space := newSpaceWith("tiny.pdf", nil)
		setLayer(space)
		failure := errors.New("the host is busy")
		space.Texts.SetError(call, failure)

		_, err := newHighlightReader(space).GetHighlights(t.Context(), "vault", "tiny.pdf", []domain.ByteRange{{Start: 0, End: 5}})

		if !errors.Is(err, ErrText) || !errors.Is(err, failure) {
			t.Errorf("%s: error %v, want ErrText wrapping %v", call, err, failure)
		}
	}
}

func TestGetHighlightsFailsForRangesThatAreNotRangesOfAText(t *testing.T) {
	reader := newHighlightReader(newSpaceWith("tiny.pdf", nil))
	tooMany := slices.Repeat([]domain.ByteRange{{Start: 0, End: 1}}, mostSpans+1)
	for name, ranges := range map[string][]domain.ByteRange{
		"none":      nil,
		"too many":  tooMany,
		"empty":     {{Start: 3, End: 3}},
		"negative":  {{Start: -1, End: 3}},
		"backwards": {{Start: 5, End: 3}},
	} {
		end, checkErr := checkRanges(ranges)
		if checkErr == nil || end != 0 {
			t.Errorf("%s checkRanges = (%d, %v), want (0, error)", name, end, checkErr)
		}
		_, err := reader.GetHighlights(t.Context(), "", "tiny.pdf", ranges)
		if failure, ok := errors.AsType[*RangeError](err); !ok || failure == nil {
			t.Errorf("%s: error %v, want a RangeError", name, err)
		}
	}

	places, err := reader.GetHighlights(t.Context(), "", "tiny.pdf", tooMany[:mostSpans])
	if err != nil || len(places) != mostSpans {
		t.Errorf("GetHighlights(mostSpans) = %d places, %v; want %d, nil", len(places), err, mostSpans)
	}
}

func TestGetHighlightsReturnsTheFailureToReachTheFile(t *testing.T) {
	for _, failure := range []error{host.ErrOutside, host.ErrNoVault} {
		space := newSpaceWith("tiny.pdf", nil)
		space.Vault.SetError("StatFile", failure)

		_, err := newHighlightReader(space).GetHighlights(t.Context(), "", "tiny.pdf", []domain.ByteRange{{Start: 0, End: 1}})

		if !errors.Is(err, failure) || errors.Is(err, ErrText) {
			t.Errorf("GetHighlights = %v, want %v", err, failure)
		}
	}
}

// repeatedTexts names the page it returns as the page after it.
type repeatedTexts struct{ *testsupport.Texts }

func (r repeatedTexts) ReadText(ctx context.Context, path string, id domain.TextVersionID, cursor string) (host.TextPage, error) {
	page, err := r.Texts.ReadText(ctx, path, id, cursor)
	if cursor != "" {
		page.NextCursor = cursor
	}
	return page, err
}

func TestGetHighlightsEndsAtAPageThatNamesItselfAsTheNext(t *testing.T) {
	space := newSpaceWith("tiny.pdf", nil)
	setLayer(space)
	reader := NewReader(
		func(domain.VaultID) host.FileReader { return space.Vault },
		func(domain.VaultID) LiveTexts { return repeatedTexts{space.Texts} }, nil)

	if _, err := reader.GetHighlights(t.Context(), "vault", "tiny.pdf", []domain.ByteRange{{Start: 0, End: 40}}); err != nil {
		t.Fatal(err)
	}

	if cursors := space.Texts.ListCursors(); !slices.Equal(cursors, []string{"", "1"}) {
		t.Errorf("the pages read are %q, want the first two", cursors)
	}
}
