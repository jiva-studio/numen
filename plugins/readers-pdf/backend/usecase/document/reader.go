// Package document reads the PDF files of a vault: the size of their pages, the places of runs of
// their text and the pages drawn as images.
package document

import (
	"context"
	"errors"
	"fmt"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/readers-pdf/backend/pdf"
)

// ErrOpen is the failure to open a file as a PDF document.
var ErrOpen = errors.New("read pdf")

// ErrNotPDF is an ErrOpen of a file that is no PDF, and ErrEncrypted one of a file that asks for a password.
var (
	ErrNotPDF    = pdf.ErrNotPDF
	ErrEncrypted = pdf.ErrEncrypted
)

// ErrPageSize is the failure to measure a page.
var ErrPageSize = errors.New("page size")

// ErrClose is the failure to close a document after it was read.
var ErrClose = errors.New("close pdf")

// PageScan is a PDF file opened for reading the size of its pages and drawing them. Close releases it.
type PageScan interface {
	Close() error
	GetPageCount() int
	GetPageSize(index int) (width, height float64, err error)
	GetFittingWidth(index, want, maxPixels int) (int, error)
	RenderJPEGAtWidth(index, width, maxPixels int) ([]byte, error)
}

// OpenPages opens the bytes of a PDF file as a PageScan.
type OpenPages func(raw []byte) (PageScan, error)

// Reader reads files from the vault a call names, opens them as pages, and reads text versions from
// the same vault.
type Reader struct {
	getFiles func(domain.VaultID) host.FileReader
	getTexts func(domain.VaultID) LiveTexts
	open     OpenPages
}

// NewReader returns a Reader that reads files from vaults, opens them with open, and reads text
// versions from texts.
func NewReader(files func(domain.VaultID) host.FileReader, texts func(domain.VaultID) LiveTexts, open OpenPages) *Reader {
	return &Reader{getFiles: files, getTexts: texts, open: open}
}

// Page is the size of one page.
type Page struct {
	Width  float64
	Height float64
}

// GetPages returns the size of each page of the PDF file in the vault, in order, and the stat of the
// bytes it read.
func (r *Reader) GetPages(ctx context.Context, vault domain.VaultID, path string) (pages []Page, stat domain.FileStat, err error) {
	raw, stat, err := r.getFiles(vault).Read(ctx, path)
	if err != nil {
		return nil, domain.FileStat{}, err
	}
	scan, err := r.open(raw)
	if err != nil {
		return nil, domain.FileStat{}, fmt.Errorf("%w: %w", ErrOpen, err)
	}
	defer func() {
		if closeErr := scan.Close(); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("%w: %w", ErrClose, closeErr))
		}
	}()

	pageCount := scan.GetPageCount()
	pages = make([]Page, 0, pageCount)
	for i := range pageCount {
		w, h, err := scan.GetPageSize(i)
		if err != nil {
			return nil, domain.FileStat{}, fmt.Errorf("%w: %w", ErrPageSize, err)
		}
		pages = append(pages, Page{Width: w, Height: h})
	}
	return pages, stat, nil
}
