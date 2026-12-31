package document

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/readers-pdf/backend/internal/adapter/pdfium"
	"github.com/jiva-studio/numen/plugins/readers-pdf/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/readers-pdf/backend/pdf"
)

// TestMain makes the folder the pools of the tests keep the compiled PDFium in.
func TestMain(m *testing.M) {
	os.Exit(testsupport.Run(m))
}

func newSpaceWith(path string, content []byte) *testsupport.Space {
	space := testsupport.NewSpace("vault")
	space.Vault.SetFile(path, content)
	return space
}

func newReader(t *testing.T, space *testsupport.Space) *Reader {
	t.Helper()
	return newReaderOn(space, testsupport.NewWorkers(t))
}

func newReaderOn(space *testsupport.Space, workers *pdfium.Workers) *Reader {
	return NewReader(
		func(domain.VaultID) host.FileReader { return space.Vault },
		func(domain.VaultID) LiveTexts { return space.Texts },
		func(raw []byte) (PageScan, error) { return workers.OpenBytes(raw) })
}

type closingContext struct {
	context.Context
	workers *pdfium.Workers
}

func (c closingContext) Err() error {
	if err := c.workers.Close(); err != nil {
		return err
	}
	return context.Canceled
}

func TestDrawPageDrawsNothingForARequestThatWasGivenUp(t *testing.T) {
	if MostPixels != 16_777_216 {
		t.Fatalf("MostPixels = %d, want 16777216", MostPixels)
	}
	space := newSpaceWith("broken.pdf", []byte("not a pdf"))
	reader := newReader(t, space)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	encoded, err := reader.drawPage(ctx, testsupport.ReadFixture(t, "tiny.pdf"), 0, 400)

	if !errors.Is(err, context.Canceled) || len(encoded) != 0 {
		t.Errorf("drew %d bytes, error %v", len(encoded), err)
	}

	_, renderErr := reader.RenderPage(t.Context(), "", "broken.pdf", 0, 400)
	if failure, ok := errors.AsType[*RenderError](renderErr); !ok || !errors.Is(failure, pdf.ErrNotPDF) || failure.Error() == "" {
		t.Errorf("RenderPage on broken.pdf = %v, want RenderError wrapping ErrNotPDF", renderErr)
	}

	workers := testsupport.NewWorkers(t)
	_, closeJoinErr := newReaderOn(space, workers).drawPage(closingContext{Context: t.Context(), workers: workers}, testsupport.ReadFixture(t, "tiny.pdf"), 0, 400)
	joined, ok := closeJoinErr.(interface{ Unwrap() []error })
	if !errors.Is(closeJoinErr, context.Canceled) || !ok || len(joined.Unwrap()) != 2 || joined.Unwrap()[1] == nil {
		t.Errorf("drawPage when worker closes = %v, want Canceled joined with the close error", closeJoinErr)
	}
}

func TestRenderPageRejectsAnInvalidPageIndex(t *testing.T) {
	reader := newReader(t, newSpaceWith("tiny.pdf", testsupport.ReadFixture(t, "tiny.pdf")))
	image, err := reader.RenderPage(t.Context(), "", "tiny.pdf", 2, 400)
	if _, ok := errors.AsType[*RenderError](err); !ok || image != nil || err.Error() != "pdf: page 2 of 2" {
		t.Errorf("RenderPage = %d bytes, %v, want the page error", len(image), err)
	}
}

func TestGetPagesListsTheSizeOfEachPage(t *testing.T) {
	space := newSpaceWith("tiny.pdf", testsupport.ReadFixture(t, "tiny.pdf"))

	pages, _, err := newReader(t, space).GetPages(t.Context(), "", "tiny.pdf")

	if err != nil || len(pages) != 2 || pages[0].Width <= 0 || pages[0].Height <= 0 {
		t.Errorf("pages %+v, error %v, want the two pages of the file with their sizes", pages, err)
	}
}

func TestGetPagesNamesTheFailureToOpenAFile(t *testing.T) {
	reader := newReader(t, newSpaceWith("broken.pdf", []byte("not a pdf")))

	_, _, err := reader.GetPages(t.Context(), "", "broken.pdf")
	if !errors.Is(err, ErrOpen) || !errors.Is(err, pdf.ErrNotPDF) {
		t.Errorf("error %v, want ErrOpen wrapping ErrNotPDF", err)
	}

	_, _, missingErr := reader.GetPages(t.Context(), "", "missing.pdf")
	if !errors.Is(missingErr, host.ErrNotExist) {
		t.Errorf("missing error %v, want ErrNotExist", missingErr)
	}
}

// unclosedScan is a document of no pages whose Close fails.
type unclosedScan struct{ PageScan }

func (unclosedScan) GetPageCount() int { return 0 }

func (unclosedScan) Close() error { return errWorker }

type unreadableScan struct{ PageScan }

func (unreadableScan) GetPageCount() int { return 1 }

func (unreadableScan) GetPageSize(int) (float64, float64, error) { return 0, 0, errWorker }

func (unreadableScan) Close() error { return nil }

type emptyScan struct{ unreadableScan }

func (emptyScan) GetPageCount() int { return 0 }

func TestGetPagesReturnsAnEmptyListForADocumentWithoutPages(t *testing.T) {
	space := newSpaceWith("tiny.pdf", nil)
	reader := NewReader(func(domain.VaultID) host.FileReader { return space.Vault }, nil, func([]byte) (PageScan, error) { return emptyScan{}, nil })
	pages, _, err := reader.GetPages(t.Context(), "", "tiny.pdf")
	if err != nil || pages == nil || len(pages) != 0 {
		t.Errorf("GetPages = %#v, %v, want an empty list", pages, err)
	}
}

func TestGetPagesNamesTheFailureToReadAPageSize(t *testing.T) {
	space := newSpaceWith("tiny.pdf", nil)
	reader := NewReader(func(domain.VaultID) host.FileReader { return space.Vault }, nil, func([]byte) (PageScan, error) { return unreadableScan{}, nil })
	pages, _, err := reader.GetPages(t.Context(), "", "tiny.pdf")
	if pages != nil || !errors.Is(err, ErrPageSize) || !errors.Is(err, errWorker) {
		t.Errorf("GetPages = %v, %v, want ErrPageSize wrapping %v", pages, err, errWorker)
	}
}

var errWorker = errors.New("the worker is away")

func TestGetPagesNamesTheFailureToCloseTheFile(t *testing.T) {
	space := newSpaceWith("tiny.pdf", nil)
	reader := NewReader(func(domain.VaultID) host.FileReader { return space.Vault }, nil, func([]byte) (PageScan, error) { return unclosedScan{}, nil })

	_, _, err := reader.GetPages(t.Context(), "", "tiny.pdf")

	if !errors.Is(err, ErrClose) || !errors.Is(err, errWorker) {
		t.Errorf("GetPages = %v, want ErrClose wrapping %v", err, errWorker)
	}
}
