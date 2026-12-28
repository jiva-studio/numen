package bookwire

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/readers-epub/backend/api"
	"github.com/jiva-studio/numen/plugins/readers-epub/backend/epub"
	"github.com/jiva-studio/numen/plugins/readers-epub/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/readers-epub/backend/usecase/books"
)

func newMethods(t *testing.T) (*Methods, *books.Reader) {
	t.Helper()
	files := testsupport.NewVault("vault")
	files.SetFile("guided.epub", testsupport.CreateGuidedEpub(t))
	files.SetFile("pictured.epub", testsupport.CreateImageEpub(t))
	files.SetFile("enc.epub", testsupport.CreateEncryptedEpub(t))
	files.SetFile("bad.epub", []byte("not an epub"))
	files.SetError("Read ../outside.epub", host.ErrOutside)
	files.SetError("Read absent.epub", host.ErrFileAbsent)
	reader := books.NewReader(func(domain.VaultID) host.FileReader { return files })
	t.Cleanup(reader.Close)
	return NewMethods(reader), reader
}

func checkAPIError(t *testing.T, err error, code server.ErrorCode, message string) {
	t.Helper()
	failure, ok := errors.AsType[*server.APIError](err)
	if !ok {
		t.Fatalf("error %v is no API error", err)
	}
	if failure.Code != code || !strings.HasPrefix(failure.Message, message) {
		t.Errorf("error is %s %q, want %s %q", failure.Code, failure.Message, code, message)
	}
}

func TestMethodsAnswerTheCodeAndMessageOfEachFailure(t *testing.T) {
	methods, _ := newMethods(t)
	ctx := t.Context()

	_, err := methods.GetBook(ctx, api.GetBookRequest{Path: ""})
	checkAPIError(t, err, server.CodeInvalidArgument, "path required")

	_, err = methods.GetBook(ctx, api.GetBookRequest{Path: "missing.epub"})
	checkAPIError(t, err, server.CodeNotFound, "read book missing.epub: ")

	_, err = methods.GetBook(ctx, api.GetBookRequest{Path: "../outside.epub"})
	checkAPIError(t, err, server.CodePermissionDenied, "path traversal outside allowed scope: path outside allowed vault root")

	_, err = methods.GetBook(ctx, api.GetBookRequest{Path: "absent.epub"})
	checkAPIError(t, err, server.CodeFailedPrecondition, "error.fileNotOnDevice")

	_, err = methods.GetBook(ctx, api.GetBookRequest{Path: "bad.epub"})
	checkAPIError(t, err, server.CodeInvalidArgument, "parse epub bad.epub: ")

	_, err = methods.ReadBookEntry(ctx, api.ReadBookEntryRequest{Path: "pictured.epub", Entry: ""})
	checkAPIError(t, err, server.CodeInvalidArgument, "entry required")

	_, err = methods.ReadBookEntry(ctx, api.ReadBookEntryRequest{Path: "enc.epub", Entry: "EPUB/c1.xhtml"})
	checkAPIError(t, err, server.CodeFailedPrecondition, "read epub: ")

	_, err = methods.ReadBookEntry(ctx, api.ReadBookEntryRequest{Path: "pictured.epub", Entry: "EPUB/cover.png", Baseline: &api.FileStat{Path: "", Size: 1, Mtime: 0}})
	checkAPIError(t, err, server.CodeFailedPrecondition, "read book pictured.epub: the file changed")

	_, err = methods.FindOffset(ctx, api.FindOffsetRequest{Path: "guided.epub", Cfi: "epubcfi(/6/4!/4/2/1:0)"})
	checkAPIError(t, err, server.CodeNotFound, "epubcfi(/6/4!/4/2/1:0) names no document of guided.epub")
}

func TestReadBookEntryAfterCloseIsUnavailable(t *testing.T) {
	methods, reader := newMethods(t)
	reader.Close()

	_, err := methods.ReadBookEntry(t.Context(), api.ReadBookEntryRequest{Path: "pictured.epub", Entry: "EPUB/cover.png"})

	checkAPIError(t, err, server.CodeUnavailable, "read book pictured.epub: the book cache is closed")
}

func TestToAPIErrorReturnsAnotherFailureAsItIs(t *testing.T) {
	failure := errors.New("disk on fire")

	if got := BuildAPIError(failure); !errors.Is(got, failure) {
		t.Errorf("ToAPIError = %v, want the failure itself", got)
	}
}

func TestMethodsAnswerTheBookAndItsPlaces(t *testing.T) {
	methods, _ := newMethods(t)
	ctx := t.Context()

	book, err := methods.GetBook(ctx, api.GetBookRequest{Path: "guided.epub"})
	if err != nil || len(book.Documents) != 2 {
		t.Fatalf("GetBook = %+v (%v), want two documents", book, err)
	}
	if book.Title != "Guided" || book.Documents[0].Path != "EPUB/c1.xhtml" {
		t.Errorf("GetBook has the title %q and starts with %q, want Guided and EPUB/c1.xhtml", book.Title, book.Documents[0].Path)
	}
	document, err := methods.ReadBookMarkup(ctx, api.ReadBookMarkupRequest{Path: "guided.epub", Document: "EPUB/c2.xhtml"})
	if err != nil || !strings.Contains(document.Markup, "Epilogue of the") {
		t.Errorf("ReadBookMarkup = %+v (%v), want the text of the second document", document, err)
	}
	place, err := methods.GetCfi(ctx, api.GetCfiRequest{Path: "guided.epub", Offset: book.Documents[1].Offset + len("Epilogue of the ")})
	if err != nil || place.Cfi != "epubcfi(/8/4!/4/2/1:17)" {
		t.Errorf("GetCfi = %+v (%v), want epubcfi(/8/4!/4/2/1:17)", place, err)
	}
	offset, err := methods.FindOffset(ctx, api.FindOffsetRequest{Path: "guided.epub", Cfi: "epubcfi(/8/4!/4/2/1:17)"})
	if err != nil || offset.Offset != book.Documents[1].Offset+len("Epilogue of the ") {
		t.Errorf("FindOffset = %+v (%v)", offset, err)
	}
}

// A book of more than a thousand documents, parts and printed pages answers the first thousand of each.
func TestTheBookAnswersAtMostAThousandOfEachList(t *testing.T) {
	book := &epub.Book{Title: "The Long Atlas", Text: "Atlas"}
	for i := range 1001 {
		book.Documents = append(book.Documents, epub.Document{Path: fmt.Sprintf("map%d.xhtml", i), Offset: i})
		book.Parts = append(book.Parts, epub.Part{Title: fmt.Sprintf("Map %d", i), Offset: i, Level: 1})
		book.Pages = append(book.Pages, epub.Page{Label: strconv.Itoa(i + 1), Offset: i})
	}

	res := BuildGetBookResponse(book)

	if len(res.Documents) != 1000 || len(res.Parts) != 1000 || len(res.PrintedPages) != 1000 {
		t.Errorf("answered %d documents, %d parts and %d pages, want 1000 of each", len(res.Documents), len(res.Parts), len(res.PrintedPages))
	}
	if last := res.Parts[len(res.Parts)-1]; last.Title != "Map 999" {
		t.Errorf("the last part answered is %q, want Map 999", last.Title)
	}
}
