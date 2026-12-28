package service

import (
	"errors"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/readers-pdf/backend/api"
	"github.com/jiva-studio/numen/plugins/readers-pdf/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/readers-pdf/backend/usecase/document"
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
		documents := NewDocumentServer(newReader(t, testsupport.NewSpaces(space)), func(string, error) {})

		_, err := documents.GetDocument(t.Context(), api.GetDocumentRequest{Path: "books/tiny.pdf"})

		if err == nil || codeOf(err) != want.Code || err.Error() != want.Error() {
			t.Errorf("GetDocument with %v = %v (%s), want %s (%s)", failure, err, codeOf(err), want.Message, want.Code)
		}
	}
}

func TestGetHighlightsOfAFileOutsideTheVaultIsDenied(t *testing.T) {
	space := newTinySpace(t, "vault")
	space.Vault.SetError("StatFile", host.ErrOutside)
	documents := NewDocumentServer(newReader(t, testsupport.NewSpaces(space)), func(string, error) {})

	_, err := documents.GetHighlights(t.Context(), api.GetHighlightsRequest{Path: "../tiny.pdf", Ranges: []api.Range{{Start: 0, End: 5}}})

	if codeOf(err) != server.CodePermissionDenied {
		t.Errorf("GetHighlights = %v, want permission_denied", err)
	}
}

func TestGetDocumentOfAFileThatIsNoPDFFailsItsPrecondition(t *testing.T) {
	space := testsupport.NewSpace("vault")
	space.Vault.SetFile("broken.pdf", []byte("%PDF-1.4 dummy"))
	documents := NewDocumentServer(newReader(t, testsupport.NewSpaces(space)), func(string, error) {})

	_, err := documents.GetDocument(t.Context(), api.GetDocumentRequest{Path: "broken.pdf"})

	if failure, isAPIError := errors.AsType[*server.APIError](err); !isAPIError || failure.Code != server.CodeFailedPrecondition || failure.Message != "error.notPDF" {
		t.Errorf("GetDocument = %v, want failed_precondition and error.notPDF", err)
	}
}

func TestGetDocumentReportsTheCauseOfAFileThatDoesNotOpen(t *testing.T) {
	space := newTinySpace(t, "vault")
	cause := errors.New("no worker")
	reader := document.NewReader(
		func(domain.VaultID) host.FileReader { return space.Vault },
		func(domain.VaultID) document.LiveTexts { return space.Texts },
		func([]byte) (document.PageScan, error) { return nil, cause },
	)
	var report error
	documents := NewDocumentServer(reader, func(_ string, err error) { report = err })

	_, err := documents.GetDocument(t.Context(), api.GetDocumentRequest{Path: "tiny.pdf"})

	if failure, isAPIError := errors.AsType[*server.APIError](err); !isAPIError || failure.Code != server.CodeFailedPrecondition || failure.Message != "error.openFailed" {
		t.Errorf("GetDocument = %v, want failed_precondition and error.openFailed", err)
	}
	if !errors.Is(report, cause) {
		t.Errorf("the report is %v, want %v", report, cause)
	}
}

func TestDocumentServerEmptyPath(t *testing.T) {
	documents := NewDocumentServer(newReader(t, testsupport.NewSpaces(testsupport.NewSpace("vault"))), func(string, error) {})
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
	documents := NewDocumentServer(newReader(t, testsupport.NewSpaces(space)), func(string, error) {})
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
