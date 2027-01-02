package textversion_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	textdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/text"
)

func (s *scene) putOCRVersion(ctx context.Context) (domain.TextVersion, error) {
	return s.versions.PutVersion(ctx, s.vault, ocr, plugin.TextPut{
		Path: scanPath, Key: "k", Kind: kindRecognition, InputHash: s.getContentHash(), Segments: []domain.TextSegment{{Text: "one"}},
	})
}

func TestRecordingAVersionFailsWithTheStoreThatFails(t *testing.T) {
	for _, operation := range []string{
		"open reader", "find size", "get versions", "open files", "write file", "read record", "read file", "open writer", "save version", "list paths",
	} {
		s, broken := newFaultyScene(t)
		broken.fail(operation)

		if _, err := s.putOCRVersion(t.Context()); !errors.Is(err, errBroken) {
			t.Errorf("%s: err = %v, want the failure of the store", operation, err)
		}
	}
}

func TestAFileThatReturnsToTheVaultNeedsItsVersionPathSaved(t *testing.T) {
	s, broken := newFaultyScene(t)
	original, put := s.files[scanPath], s.getScanPut("scanned")
	delete(s.files, scanPath)
	if _, err := s.versions.PutVersion(t.Context(), s.vault, ocr, put); err != nil {
		t.Fatal(err)
	}
	s.files[scanPath] = original
	broken.fail("set path")
	if _, err := s.versions.Texts.ListVersions(t.Context(), s.vault, scanPath, put.InputHash); !errors.Is(err, errBroken) {
		t.Fatalf("listing with a failed path update = %v", err)
	}
	broken.clear()
	s.requireLiveText(t, scanPath, "scanned")
	if records := s.stores.ListRecords(t, ""); len(records) != 1 || records[0].Version.Path != scanPath {
		t.Errorf("records after retry = %+v", records)
	}
}

func TestVersionListingPreservesFailuresReadingProperties(t *testing.T) {
	s, broken := newFaultyScene(t)
	s.files[talkPath] = []byte(talkNote)
	s.putTalkVersion(t, "article", "The article.")
	broken.fail("open vault")
	if _, err := s.versions.Texts.ListVersions(t.Context(), s.vault, talkPath, ""); !errors.Is(err, errBroken) {
		t.Errorf("listing a property version = %v, want the vault failure", err)
	}
}

func TestVersionReplacementPropagatesReadFailures(t *testing.T) {
	s, broken := newFaultyScene(t)
	s.recordScan(t)
	s.putPage(t, "first")
	for _, operation := range []string{"open files", "read file", "get versions", "open reader"} {
		broken.fail(operation)
		params := s.getScanPut("next")
		params.KeptSegmentCount = 1
		if _, err := s.versions.PutVersion(t.Context(), s.vault, ocr, params); !errors.Is(err, errBroken) {
			t.Errorf("%s: replacement error = %v", operation, err)
		}
		broken.clear()
	}
	s.requireLiveText(t, scanPath, "first")
}

func TestVersionReportsErrorsForMissingContent(t *testing.T) {
	s, broken := newFaultyScene(t)
	params := s.getScanPut("first")
	delete(s.files, scanPath)
	for _, operation := range []string{"list paths", "get versions under", "open lost", "set lost"} {
		broken.fail(operation)
		if _, err := s.versions.PutVersion(t.Context(), s.vault, ocr, params); !errors.Is(err, errBroken) {
			t.Errorf("%s: replacement error = %v", operation, err)
		}
		broken.clear()
	}
}

func TestANewVersionIsDatedByTheClock(t *testing.T) {
	s := newScene(t)

	version, err := s.putOCRVersion(t.Context())

	if err != nil || version.CreateTime.IsZero() {
		t.Errorf("PutVersion = %+v, %v, want a version dated by the clock", version, err)
	}
}

func TestAVersionWithoutAPathIsInvalid(t *testing.T) {
	s := newScene(t)
	_, err := s.versions.PutVersion(t.Context(), s.vault, ocr, plugin.TextPut{Key: "k", Kind: kindRecognition})

	if !errors.Is(err, textdomain.ErrInvalidVersion) {
		t.Errorf("err = %v, want ErrInvalidVersion", err)
	}
}

func TestAPropertyVersionWithASourceVersionIsInvalid(t *testing.T) {
	s := newScene(t)
	s.files[talkPath] = []byte(talkNote)
	source := s.putTalkVersion(t, "article", "The article.")

	_, err := s.versions.PutVersion(t.Context(), s.vault, ocr, plugin.TextPut{
		Path: talkPath, Key: "fixed", Kind: kindRecognition, Segments: []domain.TextSegment{{Text: "Fixed."}}, Source: source.GetID(),
		SourceProperty: domain.TextSourceProperty{Key: "url", Value: talkURL},
	})

	if !errors.Is(err, textdomain.ErrInvalidVersion) {
		t.Errorf("err = %v, want ErrInvalidVersion", err)
	}
}

func TestDeleteVersionFailsWithTheStoreThatFails(t *testing.T) {
	for _, operation := range []string{"get versions", "open writer", "remove version", "open files", "delete file"} {
		s, broken := newFaultyScene(t)
		s.requestText(t)
		broken.fail(operation)

		err := s.versions.DeleteVersion(t.Context(), s.vault, scanPath, s.getReaderVersion())

		if !errors.Is(err, errBroken) {
			t.Errorf("%s: err = %v, want the failure of the store", operation, err)
		}
	}
}

func TestDeletePluginVersionsFailsWithTheStoreThatFails(t *testing.T) {
	for _, operation := range []string{"get versions under", "open files", "open writer", "delete file", "remove version"} {
		s, broken := newFaultyScene(t)
		s.requestText(t)
		broken.fail(operation)

		if err := s.versions.DeletePluginVersions(t.Context(), s.vault, pdfReader); !errors.Is(err, errBroken) {
			t.Errorf("%s: err = %v, want the failure of the store", operation, err)
		}
	}
}

func TestDeletingThePluginVersionsReportsEachFileOnce(t *testing.T) {
	s := newScene(t)
	s.recordScan(t)
	s.runEntry(t, ocr)
	if _, err := s.putOCRVersion(t.Context()); err != nil {
		t.Fatal(err)
	}
	s.listener.take()

	if err := s.versions.DeletePluginVersions(t.Context(), s.vault, ocr); err != nil {
		t.Fatal(err)
	}

	if got, want := s.listener.take(), []string{scanPath}; !slices.Equal(got, want) {
		t.Errorf("reported %v, want %v", got, want)
	}
}

func TestCreateEditFailsWithTheStoreThatFails(t *testing.T) {
	for _, operation := range []string{"get versions", "open files", "write file"} {
		s, broken := newFaultyScene(t)
		s.requestText(t)
		broken.fail(operation)

		_, err := s.versions.CreateEdit(t.Context(), s.vault, textdomain.Edit{
			Path: scanPath, PluginID: proofreader, Source: s.getReaderVersion(), Segments: []domain.TextSegment{{Text: "edited"}},
		})

		if !errors.Is(err, errBroken) {
			t.Errorf("%s: err = %v, want the failure of the store", operation, err)
		}
	}
}

func TestFindLiveFailsWithTheStoreThatFails(t *testing.T) {
	for _, operation := range []string{"open reader", "get versions", "open hashes", "open files"} {
		s, broken := newFaultyScene(t)
		s.requestText(t)
		broken.fail(operation)

		if _, err := s.versions.Texts.FindLive(t.Context(), s.vault, scanPath); !errors.Is(err, errBroken) {
			t.Errorf("%s: err = %v, want the failure of the store", operation, err)
		}
	}
}

func TestFindLiveDoesNotReadAFileWithNoVersions(t *testing.T) {
	s := newScene(t)

	found, err := s.versions.Texts.FindLive(t.Context(), s.vault, scanPath)

	if err != nil || len(found.Versions) != 0 || s.reads != 0 {
		t.Errorf("FindLive = %+v, %v after %d reads, want no versions and no read", found, err, s.reads)
	}
}

func TestReadingTextFailsWithTheStoreThatFails(t *testing.T) {
	for _, operation := range []string{"open reader", "get versions", "open files", "read file"} {
		s, broken := newFaultyScene(t)
		s.requestText(t)
		broken.fail(operation)
		texts := s.versions.Texts

		_, liveErr := texts.GetLiveText(t.Context(), s.vault, scanPath, s.getContentHash())
		_, versionErr := texts.GetVersionText(t.Context(), s.vault, scanPath, s.getReaderVersion())

		if !errors.Is(liveErr, errBroken) {
			t.Errorf("%s: GetLiveText err = %v, want the failure of the store", operation, liveErr)
		}
		if !errors.Is(versionErr, errBroken) {
			t.Errorf("%s: GetVersionText err = %v, want the failure of the store", operation, versionErr)
		}
	}
}

func TestTheTextOfAVersionTheFileDoesNotHaveIsNoText(t *testing.T) {
	s := newScene(t)
	s.requestText(t)
	unknown := domain.NewTextVersionID(ocr, "missing")
	texts := s.versions.Texts

	_, textErr := texts.GetVersionText(t.Context(), s.vault, scanPath, unknown)
	_, pageErr := texts.GetTextPage(t.Context(), s.vault, scanPath, unknown, "")
	_, rangeErr := texts.GetTextRange(t.Context(), s.vault, scanPath, unknown, 0, 0)

	for name, err := range map[string]error{"text": textErr, "page": pageErr, "range": rangeErr} {
		if !errors.Is(err, textdomain.ErrNoText) {
			t.Errorf("%s: err = %v, want ErrNoText", name, err)
		}
	}
}

func TestALongTextIsReadInPagesOfAThousandSegments(t *testing.T) {
	s := newScene(t)
	s.reader.make = func(string, domain.VersionText, bool) []domain.TextSegment {
		segments := make([]domain.TextSegment, 1001)
		for i := range segments {
			segments[i] = domain.TextSegment{Text: "word "}
		}
		return segments
	}
	s.requestText(t)
	texts := s.versions.Texts

	first, err := texts.GetTextPage(t.Context(), s.vault, scanPath, s.getReaderVersion(), "")
	if err != nil || len(first.Segments) != 1000 || first.NextCursor != "1000" {
		t.Fatalf("first page = %d segments, next %q, %v, want 1000 and next 1000", len(first.Segments), first.NextCursor, err)
	}
	second, err := texts.GetTextPage(t.Context(), s.vault, scanPath, s.getReaderVersion(), first.NextCursor)
	if err != nil || len(second.Segments) != 1 || second.NextCursor != "" {
		t.Fatalf("second page = %d segments, next %q, %v, want 1 and no next", len(second.Segments), second.NextCursor, err)
	}
	fromStart, err := texts.GetTextPage(t.Context(), s.vault, scanPath, s.getReaderVersion(), "0")
	if err != nil || len(fromStart.Segments) != 1000 {
		t.Errorf("the page at cursor 0 = %d segments, %v, want 1000", len(fromStart.Segments), err)
	}
	atEnd, err := texts.GetTextPage(t.Context(), s.vault, scanPath, s.getReaderVersion(), "1001")
	if err != nil || len(atEnd.Segments) != 0 {
		t.Errorf("the page at the end = %d segments, %v, want an empty page", len(atEnd.Segments), err)
	}
	for _, cursor := range []string{"-1", "1002"} {
		if _, err := texts.GetTextPage(t.Context(), s.vault, scanPath, s.getReaderVersion(), cursor); !errors.Is(err, textdomain.ErrNoText) {
			t.Errorf("cursor %s: err = %v, want ErrNoText", cursor, err)
		}
	}
}

func TestARangeWithANegativeStartOrLengthIsAnError(t *testing.T) {
	s := newRiverScene(t)

	for _, bounds := range [][2]int{{-1, 0}, {0, -1}} {
		_, err := s.versions.Texts.GetTextRange(t.Context(), s.vault, scanPath, s.getReaderVersion(), bounds[0], bounds[1])
		if err == nil {
			t.Errorf("start %d, length %d: no error", bounds[0], bounds[1])
		}
	}
}

func TestARangeLongerThanTheRestOfTheTextEndsWithTheText(t *testing.T) {
	s := newRiverScene(t)

	got, err := s.versions.Texts.GetTextRange(t.Context(), s.vault, scanPath, s.getReaderVersion(), 33, 30)

	if err != nil || got.Start != 33 || !slices.Equal(got.Segments, getRiverPages()[2:]) {
		t.Errorf("GetTextRange = %+v, %v, want the last segment", got, err)
	}
}

func TestARangeOfOneByteCoversOneByte(t *testing.T) {
	s := newRiverScene(t)

	got, err := s.versions.Texts.GetTextRange(t.Context(), s.vault, scanPath, s.getReaderVersion(), 8, 1)

	var text strings.Builder
	for _, one := range got.Segments {
		text.WriteString(one.Text)
	}
	if err != nil || got.Start != 8 || text.String() != " " {
		t.Errorf("GetTextRange = %+v, %v, want the space after the first word", got, err)
	}
}

func TestTheLiveVersionOfAVaultTextIsFoundOrIsNoText(t *testing.T) {
	s, broken := newFaultyScene(t)
	vaultTexts, err := s.versions.Texts.Open(s.vault)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := vaultTexts.FindLiveVersion(t.Context(), scanPath, s.getContentHash()); !errors.Is(err, textdomain.ErrNoText) {
		t.Errorf("with no version: err = %v, want ErrNoText", err)
	}
	s.requestText(t)

	live, err := vaultTexts.FindLiveVersion(t.Context(), scanPath, s.getContentHash())
	if err != nil || live != s.getReaderVersion() {
		t.Errorf("FindLiveVersion = %q, %v, want %q", live, err, s.getReaderVersion())
	}
	broken.fail("get versions")
	if _, err := vaultTexts.FindLiveVersion(t.Context(), scanPath, s.getContentHash()); !errors.Is(err, errBroken) {
		t.Errorf("with a failing store: err = %v, want the failure of the store", err)
	}
}

func TestListingAFileWithNoVersionsOpensNoVersionFile(t *testing.T) {
	s, broken := newFaultyScene(t)
	broken.fail("open files")

	listing, err := s.versions.Texts.ListVersions(t.Context(), s.vault, scanPath, s.getContentHash())

	if err != nil || len(listing.Versions) != 0 {
		t.Errorf("ListVersions = %+v, %v, want no versions", listing, err)
	}
}

func TestListingVersionsNotMadeFromAPropertyOpensNoVault(t *testing.T) {
	s, broken := newFaultyScene(t)
	s.requestText(t)
	broken.fail("open vault")

	listing, err := s.versions.Texts.ListVersions(t.Context(), s.vault, scanPath, s.getContentHash())

	if err != nil || listing.Live != s.getReaderVersion() {
		t.Errorf("ListVersions = %+v, %v, want the reader version live", listing, err)
	}
}

func TestListingFailsWithTheStoreOrVaultThatFails(t *testing.T) {
	for _, operation := range []string{"get versions", "open files", "open vault", "read"} {
		s, broken := newFaultyScene(t)
		s.files[talkPath] = []byte(talkNote)
		s.putTalkVersion(t, "article", "The article.")
		broken.fail(operation)
		texts := s.versions.Texts

		_, listErr := texts.ListVersions(t.Context(), s.vault, talkPath, domain.HashContent(s.files[talkPath]))
		_, targetErr := texts.ListTargetVersions(t.Context(), s.vault, talkPath)

		if !errors.Is(listErr, errBroken) || !errors.Is(targetErr, errBroken) {
			t.Errorf("%s: ListVersions err = %v and ListTargetVersions err = %v, want the failure", operation, listErr, targetErr)
		}
	}
}

func TestListingTheVersionsOfAnUnreadableFileIsNoText(t *testing.T) {
	s, broken := newFaultyScene(t)
	s.requestText(t)
	broken.fail("stat")

	_, err := s.versions.Texts.ListFileVersions(t.Context(), s.vault, scanPath)

	if !errors.Is(err, textdomain.ErrNoText) || !errors.Is(err, errBroken) {
		t.Errorf("err = %v, want ErrNoText with the failure", err)
	}
}

func TestTheTargetVersionsOfAFileWithNoVersionsAreAnEmptyList(t *testing.T) {
	s := newScene(t)

	got, err := s.versions.Texts.ListTargetVersions(t.Context(), s.vault, scanPath)

	if err != nil || got == nil || len(got) != 0 {
		t.Errorf("ListTargetVersions = %#v, %v, want an empty list", got, err)
	}
}

func TestTheTargetVersionsFailWhenTheFileCannotBeHashed(t *testing.T) {
	s, broken := newFaultyScene(t)
	s.requestText(t)
	broken.fail("open hashes")

	if _, err := s.versions.Texts.ListTargetVersions(t.Context(), s.vault, scanPath); !errors.Is(err, errBroken) {
		t.Errorf("err = %v, want the failure of the store", err)
	}
}

func TestAFileIsATextSourceOnlyWithVersions(t *testing.T) {
	s, broken := newFaultyScene(t)
	texts := s.versions.Texts

	before, beforeErr := texts.IsTextSource(t.Context(), s.vault, scanPath)
	s.requestText(t)
	after, afterErr := texts.IsTextSource(t.Context(), s.vault, scanPath)
	broken.fail("get versions")
	_, brokenErr := texts.IsTextSource(t.Context(), s.vault, scanPath)

	if before || beforeErr != nil || !after || afterErr != nil {
		t.Errorf("IsTextSource = %v, %v before and %v, %v after the first version, want false then true", before, beforeErr, after, afterErr)
	}
	if !errors.Is(brokenErr, errBroken) {
		t.Errorf("with a failing store: err = %v, want the failure of the store", brokenErr)
	}
}
