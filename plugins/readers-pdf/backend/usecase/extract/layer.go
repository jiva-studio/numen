package extract

import (
	"fmt"
	"strings"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/readers-pdf/backend/pdf"
	"github.com/jiva-studio/numen/plugins/readers-pdf/backend/textlayer"
)

// Engine reads PDF files: their text, their parts and the places of their words.
type Engine interface {
	Read(raw []byte) (*pdf.Book, error)
	FindHighlights(book *pdf.Book, raw []byte, pages []int) ([]pdf.HighlightBox, error)
}

// layer is one file's bytes and the document read from them.
type layer struct {
	hash string
	raw  []byte
	book *pdf.Book
}

func (l layer) hasText() bool { return strings.TrimSpace(l.book.Text) != "" }

// layerReader reads the text layer of PDF content through the PDF engine. It keeps the last layer
// read, so content read twice in a row is parsed once.
type layerReader struct {
	engine Engine

	mu   sync.Mutex
	last layer
}

func newLayerReader(engine Engine) *layerReader {
	return &layerReader{engine: engine, mu: sync.Mutex{}, last: layer{hash: "", raw: nil, book: nil}}
}

func (r *layerReader) readLayer(hash string, raw []byte) (layer, error) {
	r.mu.Lock()
	last := r.last
	r.mu.Unlock()
	// gomutants:disable-next-line EXPRESSION_REMOVE,CONDITIONALS_NEGATION reason="last.book is non-nil whenever last.hash matches a non-empty content hash"
	if last.book != nil && last.hash == hash {
		return last, nil
	}
	book, err := r.engine.Read(raw)
	if err != nil {
		return layer{}, fmt.Errorf("%w: %w", errUnreadable, err)
	}
	read := layer{hash: hash, raw: raw, book: book}
	r.mu.Lock()
	r.last = read
	r.mu.Unlock()
	return read, nil
}

func (r *layerReader) getSegments(l layer) ([]domain.TextSegment, error) {
	return textlayer.GetSegments(l.book, func(pages []int) ([]pdf.HighlightBox, error) {
		return r.engine.FindHighlights(l.book, l.raw, pages)
	})
}
