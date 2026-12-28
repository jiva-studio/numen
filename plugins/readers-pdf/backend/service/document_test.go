package service

import (
	"errors"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/readers-pdf/backend/api"
	"github.com/jiva-studio/numen/plugins/readers-pdf/backend/internal/testsupport"
)

func TestAFailureToReadTheFileHasItsCode(t *testing.T) {
	for failure, want := range map[error]server.APIError{
		host.ErrOutside:    {Code: server.CodePermissionDenied, Message: host.ErrOutside.Error()},
		host.ErrNoVault:    {Code: server.CodePermissionDenied, Message: host.ErrNoVault.Error()},
		host.ErrFileAbsent: {Code: server.CodeFailedPrecondition, Message: "error.fileNotOnDevice"},
		host.ErrNotExist:   {Code: server.CodeNotFound, Message: host.ErrNotExist.Error()},
	} {
		space := testsupport.NewSpace("vault")
		space.Vault.SetError("Read", failure)
		documents := NewDocumentServer(newReader(t, testsupport.NewSpaces(space)))

		_, err := documents.GetDocument(t.Context(), api.GetDocumentRequest{Path: "books/tiny.pdf"})

		if err == nil || codeOf(err) != want.Code || err.Error() != want.Error() {
			t.Errorf("GetDocument with %v = %v (%s), want %s (%s)", failure, err, codeOf(err), want.Message, want.Code)
		}
	}
}

func TestGetHighlightsOfAFileOutsideTheVaultIsDenied(t *testing.T) {
	space := newTinySpace(t, "vault")
	space.Vault.SetError("StatFile", host.ErrOutside)
	documents := NewDocumentServer(newReader(t, testsupport.NewSpaces(space)))

	_, err := documents.GetHighlights(t.Context(), api.GetHighlightsRequest{Path: "../tiny.pdf", Ranges: []api.Range{{Start: 0, End: 5}}})

	if codeOf(err) != server.CodePermissionDenied {
		t.Errorf("GetHighlights = %v, want permission_denied", err)
	}
}

func TestGetDocumentOfAFileThatIsNoPDFFailsItsPrecondition(t *testing.T) {
	space := testsupport.NewSpace("vault")
	space.Vault.SetFile("broken.pdf", []byte("%PDF-1.4 dummy"))
	documents := NewDocumentServer(newReader(t, testsupport.NewSpaces(space)))

	_, err := documents.GetDocument(t.Context(), api.GetDocumentRequest{Path: "broken.pdf"})

	if failure, isAPIError := errors.AsType[*server.APIError](err); !isAPIError || failure.Code != server.CodeFailedPrecondition || failure.Message != "error.notPDF" {
		t.Errorf("GetDocument = %v, want failed_precondition and error.notPDF", err)
	}
}

func TestDocumentServerEmptyPath(t *testing.T) {
	documents := NewDocumentServer(newReader(t, testsupport.NewSpaces(testsupport.NewSpace("vault"))))
	ctx := t.Context()

	if _, err := documents.GetDocument(ctx, api.GetDocumentRequest{Path: ""}); codeOf(err) != server.CodeInvalidArgument || !strings.Contains(err.Error(), "error.pathRequired") {
		t.Errorf("GetDocument with empty path = %v, want the path required", err)
	}
	if _, err := documents.GetHighlights(ctx, api.GetHighlightsRequest{Path: ""}); codeOf(err) != server.CodeInvalidArgument || !strings.Contains(err.Error(), "error.pathRequired") {
		t.Errorf("GetHighlights with empty path = %v, want the path required", err)
	}
}

func TestGetDocumentReturnsTheStatOfTheFileAsItIsNow(t *testing.T) {
	space := testsupport.NewSpace("vault")
	documents := NewDocumentServer(newReader(t, testsupport.NewSpaces(space)))
	for _, name := range []string{"tiny.pdf", "labels.pdf"} {
		space.Vault.SetFile("books/book.pdf", testsupport.ReadFixture(t, name))
		stat, err := space.Vault.StatFile(t.Context(), "books/book.pdf")
		if err != nil {
			t.Fatal(err)
		}

		got, err := documents.GetDocument(t.Context(), api.GetDocumentRequest{Path: "books/book.pdf"})

		want := api.FileStat{Path: "books/book.pdf", Size: stat.Size, Mtime: stat.ModTime.UnixNano()}
		if err != nil || got.Stat == nil || *got.Stat != want {
			t.Errorf("GetDocument of %s returned the stat %+v (%v), want %+v", name, got.Stat, err, want)
		}
	}
}
