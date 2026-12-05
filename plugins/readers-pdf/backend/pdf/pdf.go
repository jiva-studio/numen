// Package pdf names what is read from a PDF file: the text, the pages, the parts and the places of
// words. The same bytes produce the same text at the same offsets, so stored offsets stay valid.
//
// A document is read in the order it is paginated: every page's text layer, in
// order, as one stream. Everything the document names — an outline entry, a
// printed page — is an offset into that stream.
//
// A page with an empty text layer is an ordinary page. A document with no text
// on any page is a scan, and it yields empty text and not a not-a-PDF error.
package pdf

import (
	"errors"
	"sort"
)

// A Book is one PDF file, read.
type Book struct {
	Title string

	Text string

	Pages []Page

	Parts []Part

	Structure Structure
}

// A Part is a named division of the document.
type Part struct {
	Title  string
	Offset int
	Level  int
}

// A Page is one page of the document, at the offset where its text begins.
//
// It carries no name. A document that numbers its pages and a viewer that opens
// them count differently, and two numbers for one page risk identifying the
// wrong page.
type Page struct {
	Offset int
}

// A Structure is the tier that supplied the document's parts. Each tier is tried
// only when the one before it yields nothing.
type Structure string

const (
	// FromOutline is the structure when the document's own outline named its places.
	FromOutline Structure = "outline"
	// FromNothing is the structure when the document names no parts. This is an ordinary result,
	// and the usual one: a text layer carries the size of its type and not the
	// meaning of it, so there is no second tier to fall to.
	FromNothing Structure = "none"
)

// The ways a file can fail to be a document.
var (
	ErrNotPDF    = errors.New("these bytes do not open as a PDF")
	ErrEncrypted = errors.New("pdf: the file is encrypted")
)

// A Location is where an offset in the text falls.
type Location struct {
	Part       string
	PartOffset int
	Page       int
}

// Locate answers where one offset in the document's text is.
func (b *Book) Locate(offset int) Location {
	var loc Location
	if i := getPrecedingIndex(len(b.Parts), offset, func(i int) int { return b.Parts[i].Offset }); i >= 0 {
		loc.Part, loc.PartOffset = b.Parts[i].Title, b.Parts[i].Offset
	}
	// gomutants:disable-next-line CONDITIONALS_BOUNDARY,INTEGER_DECREMENT,INTEGER_INCREMENT reason="page index matches when preceding index is non-negative"
	if i := getPrecedingIndex(len(b.Pages), offset, func(i int) int { return b.Pages[i].Offset }); i >= 0 {
		loc.Page = i
	}
	return loc
}

func getPrecedingIndex(n, offset int, offsetOf func(int) int) int {
	return sort.Search(n, func(i int) bool { return offsetOf(i) > offset }) - 1
}
