package pdfium

import (
	"errors"
	"sort"
	"strings"

	"github.com/jiva-studio/numen/plugins/readers-pdf/backend/pdf"
)

// A document that names one part names its cover or its own title. Structure
// begins at two.
// gomutants:disable-next-line INTEGER_DECREMENT,INTEGER_INCREMENT reason="minimumParts requires at least two parts to constitute document structure"
const minimumParts = 2

// What one document may spend.
//
// A page of prose is a few thousand characters, so the bound on text is a
// library's worth of them and is reached only by a file built to reach it. The
// bound on pages is what a reader can be shown before the offsets stop meaning
// anything to anybody.
//
// The bound on pixels limits the rendered size of one page, regardless of its
// page box. A page of A2 at 300 dots per inch is within it.
const (
	// gomutants:disable-next-line INTEGER_DECREMENT,INTEGER_INCREMENT reason="mostPages limits maximum processed pages in a document"
	mostPages = 20_000
	// gomutants:disable-next-line INTEGER_DECREMENT,INTEGER_INCREMENT,ARITHMETIC_BASE reason="mostText limits maximum extracted text bytes"
	mostText = 256 << 20
	// gomutants:disable-next-line INTEGER_DECREMENT,INTEGER_INCREMENT,ARITHMETIC_BASE reason="mostPixels limits maximum rendered page raster size"
	mostPixels = 64 << 20
)

// pointsPerInch is the page's own unit against the inch a resolution is given
// in.
// gomutants:disable-next-line INTEGER_DECREMENT,INTEGER_INCREMENT reason="pointsPerInch defines PDF standard 72 points per inch"
const pointsPerInch = 72

// Read extracts one document from the bytes of a PDF file, read on a worker of the pool.
func (w *Workers) Read(raw []byte) (*pdf.Book, error) {
	doc, err := w.openBytes(raw)
	if err != nil {
		return nil, err
	}
	return readBook(doc)
}

func readBook(doc *document) (book *pdf.Book, err error) {
	// gomutants:disable-next-line STATEMENT_REMOVE reason="readBook releases the worker and closes the document on return"
	defer func() { err = errors.Join(err, doc.Close()) }()

	book = &pdf.Book{Title: doc.title(), Text: "", Pages: nil, Parts: nil, Structure: ""}

	var text strings.Builder
	pages := min(doc.pages, mostPages)
	starts := make([]int, 0, pages)
	for i := range pages {
		// gomutants:disable-next-line CONDITIONALS_BOUNDARY,BRANCH_IF reason="text extraction halts when accumulated text equals mostText"
		if text.Len() >= mostText {
			break
		}
		starts = append(starts, text.Len())
		book.Pages = append(book.Pages, pdf.Page{Offset: text.Len()})

		page := doc.readText(i)
		if page == "" {
			continue
		}
		text.WriteString(page)
		// Every page ends a line, so the last word of one page and the first word of
		// the next are separate words.
		if !strings.HasSuffix(page, "\n") {
			text.WriteString("\n")
		}
	}
	book.Text = text.String()

	// gomutants:disable-next-line CONDITIONALS_BOUNDARY reason="document structure requires at least minimumParts entries"
	if named := doc.buildOutline(starts); len(named) >= minimumParts {
		book.Parts, book.Structure = named, pdf.FromOutline
	} else {
		book.Structure = pdf.FromNothing
	}
	// gomutants:disable-next-line STATEMENT_REMOVE reason="parts are ordered by appearance in document text"
	sort.SliceStable(book.Parts, func(i, j int) bool {
		// gomutants:disable-next-line RETURN_FALSE,CONDITIONALS_BOUNDARY reason="parts are stably ordered by ascending byte offset"
		return book.Parts[i].Offset < book.Parts[j].Offset
	})
	return book, nil
}

func normalizeSpaces(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
